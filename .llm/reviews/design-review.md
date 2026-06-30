# Design & Architecture Review: gorai-gps

**Date:** 2026-04-12
**Scope:** component/nmea/, service/logger/, pkg/gps/, framework interface compliance
**Reviewer:** Automated design review

---

## Summary

The gorai-gps module is well-structured overall. The component/nmea layer properly implements the gorai framework registration pattern and sensor.GPS interface. The pkg/gps layer provides clean, framework-independent NMEA parsing. The service/logger layer follows the service registration pattern correctly. The main issues are duplicated code across architectural layers, thread-safety gaps in the standalone publisher/logger, and a Reconfigure method that does not restart the reader to apply the new config.

---

## Findings

### CRITICAL

**C-1: Reconfigure does not restart the reader goroutine**
- File: `component/nmea/gps.go:468-481`
- `Reconfigure` updates `g.config` but does not stop/restart the `runReader` goroutine. If the device path or baud rate changes, the old reader continues using the old serial port. The new config is stored but never takes effect until the component is fully stopped and restarted.
- Impact: Runtime reconfiguration silently fails to apply hardware changes.

**C-2: Publisher statistics are not thread-safe**
- File: `pkg/gps/publisher/publisher.go:47-48`
- `lineCount` and `errorCount` are plain `int64` fields, read and written without synchronization. `readAndPublish` (line 243-264) increments them from a goroutine while `GetStatistics` (line 126-128) reads them from any goroutine. This is a data race.
- The component layer (`component/nmea/gps.go`) correctly uses `atomic.Int64` for the same purpose.

---

### HIGH

**H-1: Duplicated Simulator implementation**
- Files: `component/nmea/simulator.go` and `pkg/gps/publisher/simulator.go`
- These are near-identical copies (~250 lines each) of the same GPS simulator: same constants, same data, same algorithms. The component/nmea version has minor cleanups (unexported `satellite` type, slightly tighter formatting) but is functionally the same.
- Recommendation: The component should delegate to a single simulator in `pkg/gps/` or reuse the publisher's simulator.

**H-2: Duplicated GPSMessage type**
- Files: `pkg/gps/types.go:9-15`, `pkg/gps/publisher/publisher.go:33-37`, `pkg/gps/logger/logger.go:33-37`
- `GPSMessage` is defined three times with identical structure. The component layer correctly imports from `pkg/gps`, but the publisher and logger packages each define their own copy.
- Impact: If the wire format changes, three definitions must be updated.

**H-3: Duplicated NATS connection retry logic**
- Files: `pkg/gps/publisher/publisher.go:131-171` and `pkg/gps/logger/logger.go:123-163`
- Nearly identical ~40-line retry loops with the same options, timing, and error handling.
- Recommendation: Extract to a shared helper in `pkg/gps/` or a NATS utility package.

**H-4: Subject naming inconsistency between layers**
- The component layer uses the framework's `subjects.Builder` (producing `gorai.<robot_id>.<component>.data`), while the standalone publisher uses `fmt.Sprintf("%s.%s.gps.nmea", ...)` (producing `<ns>.<robot>.gps.nmea`).
- Files: `component/nmea/gps.go:138-139` vs `pkg/gps/publisher/publisher.go:101`
- Impact: The standalone publisher uses a hardcoded "gps.nmea" segment in the subject, while the component layer uses the instance name as the component segment and "data" as the message type. These are incompatible subject names -- a logger subscribing to one format will not receive messages from the other.

**H-5: Namespace/robot_id precedence chain is fragile**
- Files: `component/nmea/gps.go:97-106`, `service/logger/logger.go:88-97`
- The code checks `namespace`, then `robot_name`, then `robot_id`, each overwriting the previous. The last one wins silently. If a config has all three, only `robot_id` is used, but the user has no way to know which took precedence.
- Recommendation: Document the precedence, or reject configs with conflicting values.

---

### MEDIUM

**M-1: Simulator is not safe for concurrent use**
- Files: `component/nmea/simulator.go:107-124`, `pkg/gps/publisher/simulator.go:126-150`
- `Simulator.updatePosition` mutates `s.latitude` and `s.longitude` from the goroutine spawned in `Scanner`. If the `Simulator` struct is accessed from multiple goroutines (e.g., tests, future instrumentation), there is no mutex protection.
- Currently safe in practice because only the `Scanner` goroutine calls it, but the API does not enforce this.

**M-2: `getSentenceType` has dead code and fragile parsing**
- File: `component/nmea/gps.go:346-365`
- The conditional checking for `$GN` or `$GP` prefix always sets `start = 3` regardless of outcome -- the branch is dead. This also fails for talker IDs that are not exactly 2 characters after `$` (e.g., `$GNGGA` works, but any future 3-char talker ID would break).
- The function assumes the prefix is always `$XX` (2-char talker ID), which is correct for NMEA 0183 but the dead branch suggests confusion.

**M-3: NMEA parsing does not validate checksums before updating state**
- File: `component/nmea/gps.go:269` (calls `parseNMEA` before any checksum validation)
- `readAndPublish` calls `parseNMEA(line)` and publishes the message without ever calling `ValidateChecksum`. The `ValidateChecksum` function exists in `pkg/gps/nmea.go:172` but is never used by the component.
- Impact: Corrupted sentences will update internal GPS state and be published to NATS.

**M-4: Logger service handleMessage extracts sentence type unsafely**
- File: `service/logger/logger.go:208-209`
- `gpsMsg.Sentence[3:6]` assumes the sentence is at least 6 bytes, which is guarded by `len(gpsMsg.Sentence) >= 6`, but does not check for the `$` prefix first. A 6-char non-NMEA string would produce a garbage key for the `sentenceDescriptions` lookup.
- Low risk because the publisher filters non-NMEA lines, but the logger trusts the wire format.

**M-5: `Readings()` computes accuracy inline with duplicated logic**
- File: `component/nmea/gps.go:451-465`
- `horizontal_accuracy: g.hdop * 5.0` and `vertical_accuracy: g.hdop * 8.0` are computed in both `Readings()` (line 462-463) and `Accuracy()` (line 415). The magic multipliers 5.0 and 8.0 should be named constants, and `Readings()` should call `Accuracy()` to avoid divergence.

**M-6: Prometheus metrics are package-level singletons with no instance discrimination**
- Files: `component/nmea/gps.go:34-48`, `service/logger/logger.go:32-42`
- If two GPS components are instantiated (e.g., dual-GPS setup), they share the same counters. There is no label for instance name. The `promauto.NewCounter` calls will also panic on duplicate registration if the package is imported from multiple test binaries.
- Recommendation: Use `prometheus.NewCounterVec` with an "instance" label and register per-instance.

**M-7: The `valid` field from RMC parsing is stored but never exposed**
- File: `component/nmea/gps.go:71` (field), `gps.go:341` (set), never read outside `Readings`
- The `g.valid` field tracks whether the GPS has a valid fix from the RMC sentence, but it is not included in `Readings()`, not used in `Fix()`, and not exposed through any interface method.
- Impact: Consumers cannot distinguish between "no data received yet" and "GPS reports invalid fix."

**M-8: `Accuracy()` returns hardcoded fallback without indicating no-fix**
- File: `component/nmea/gps.go:413-416`
- When `hdop == 0` (no GGA received yet), the method returns `(99.9 * 5.0, 99.9 * 8.0, nil)` -- no error. The caller has no way to distinguish "very poor accuracy" from "no data available."

---

### LOW

**L-1: `readAndPublish` busy-loops on scanner**
- File: `component/nmea/gps.go:242-249`
- The `select` on `ctx.Done()` and `stopCh` with a `default` case means the loop will spin if `scanner.Scan()` returns immediately without blocking (e.g., broken pipe that returns EOF immediately). In practice, `scanner.Scan()` blocks on I/O so this is not an issue for normal operation, but a tight loop is possible on error paths.

**L-2: `config` field accessed without holding `mu` in `Start`**
- File: `component/nmea/gps.go:165`
- `g.config.Device` is read at line 165 after `g.mu.Unlock()` at line 161. The `Start` method reads config fields without the lock in the log statement and in `runReader`. While `Start` is typically called once before any concurrent access, this is technically unsafe if `Reconfigure` is called concurrently.

**L-3: `addChecksum` is duplicated between the two simulator files**
- Files: `component/nmea/simulator.go:250-257`, `pkg/gps/publisher/simulator.go:322-330`
- Also `formatLatitude` and `formatLongitude` are duplicated.

**L-4: Logger `Service` does not implement `Startable` assertion**
- File: `service/logger/logger.go`
- Unlike the GPS component which has `var _ sensor.GPS = (*GPS)(nil)`, the logger service has no compile-time assertion for the `robot.Startable` interface. The `resource.Resource` assertion exists in tests but not in the source file.

**L-5: Constructor returns `any` instead of the interface type**
- Files: `component/nmea/gps.go:86`, `service/logger/logger.go:77`
- Both `New` functions return `(any, error)` as required by `registry.Constructor`, but this means the compiler cannot verify the returned type satisfies all required interfaces at the construction site. The compile-time check `var _ sensor.GPS = (*GPS)(nil)` at line 564 mitigates this.

**L-6: `pkg/gps/publisher` uses `log.Logger` while `component/nmea` uses `slog.Logger`**
- Files: `pkg/gps/publisher/publisher.go:43` vs `component/nmea/gps.go:56`
- The standalone publisher uses the stdlib `log.Logger` while the framework component uses structured `slog.Logger`. This is an inconsistency that could cause confusion, though it reflects the different maturity of the two layers.

**L-7: The `Simulator.Read` method always returns an error**
- File: `pkg/gps/publisher/simulator.go:76-79`
- `Read(p []byte)` returns `fmt.Errorf("use scanner interface instead")`. This implements `io.Reader` incorrectly -- it should either not implement it, or work properly. The `Close()` method is similarly a no-op. These methods add interface surface area with no value.

---

## Interface Compliance

### sensor.GPS (component/nmea/gps.go)

| Method | Status | Notes |
|--------|--------|-------|
| `Name() resource.Name` | PASS | |
| `Reconfigure(ctx, deps, conf) error` | PASS | Signature correct, but see C-1 |
| `DoCommand(ctx, cmd) (map[string]any, error)` | PASS | |
| `Close(ctx) error` | PASS | |
| `Position(ctx) (lat, lng, alt, err)` | PASS | |
| `LinearVelocity(ctx) (x, y, z, err)` | PASS | |
| `Accuracy(ctx) (h, v, err)` | PASS | |
| `Fix(ctx) (FixType, error)` | PASS | |
| `GetHeading(ctx) (float64, error)` | PASS | |
| `GetSatellitesUsed(ctx) (int, error)` | PASS | |
| Compile-time check | PASS | `var _ sensor.GPS = (*GPS)(nil)` at line 564 |

### resource.Resource (service/logger/logger.go)

| Method | Status | Notes |
|--------|--------|-------|
| `Name() resource.Name` | PASS | |
| `Reconfigure(ctx, deps, conf) error` | PASS | |
| `DoCommand(ctx, cmd) (map[string]any, error)` | PASS | |
| `Close(ctx) error` | PASS | |

### robot.Startable (both)

| Method | Status | Notes |
|--------|--------|-------|
| `Start(ctx) error` | PASS | Both implement it; see L-4 for missing assertion |

---

## Registration Pattern

- `component/nmea`: `registry.RegisterComponent("gps", "nmea", New)` -- correct
- `service/logger`: `registry.RegisterService("gps", "logger", New)` -- correct
- Both use `init()` for self-registration, matching the gorai caddy model

---

## Architecture Positives

1. Clean separation between framework-independent NMEA parsing (`pkg/gps/`) and framework-dependent component (`component/nmea/`)
2. Proper use of `sync.RWMutex` for GPS state and `atomic.Int64` for counters in the component layer
3. Idempotent `Close` using `sync.Once` for the stop channel
4. Graceful shutdown with timeout and WaitGroup
5. NATS subject construction via the framework's `subjects.Builder`
6. Input validation on namespace and instance name with regex
7. Config parsing handles both flat and nested attribute layouts
8. Compile-time interface assertion for `sensor.GPS`
