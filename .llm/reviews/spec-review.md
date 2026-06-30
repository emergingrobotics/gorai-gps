# Spec Compliance Review: gorai-gps

**Date:** 2026-04-12
**Reviewer:** Automated (Claude)
**Scope:** All REQ-* requirements in REQUIREMENTS.md v2.0

---

## Summary

The implementation covers the majority of requirements well. The primary issues are: old directories that should have been deleted still exist (high), the `publishErrors` Prometheus counter is never incremented (high), the logger verbose sentence type extraction skips the `$` prefix incorrectly for some sentence formats (medium), and a few minor spec deviations.

---

## Findings

### REQ-PUB-1: Self-registration -- PASS
- `component/nmea/gps.go:29-31`: `init()` calls `registry.RegisterComponent("gps", "nmea", New)`.

### REQ-PUB-2: Constructor signature -- PASS
- `component/nmea/gps.go:86`: `New(ctx context.Context, deps registry.Dependencies, conf registry.Config) (any, error)` matches `registry.Constructor`.

### REQ-PUB-3: Constructor behavior -- PASS
- Config parsed (line 88), NATS extracted (lines 126-133), logger extracted (lines 115-123), robot name extracted (lines 97-106), subject built (lines 137-138), no goroutines started.

### REQ-PUB-4: Start method -- PASS
- `component/nmea/gps.go:156`: `Start(ctx context.Context) error` implemented. Checks device path, opens serial/simulator, starts background goroutine.

### REQ-PUB-5: NMEA reading loop -- PASS (with one issue)
- Lines 240-304: Reads lines, trims whitespace, skips empty lines, skips non-NMEA, parses, publishes, logs errors. Stops on context cancel or stop channel.
- **Finding:** Line 271 increments `g.lineCount` before publishing (line 287). The spec says "increment the lines-published counter" (step 7, after publish). The counter name `lineCount` vs spec `lines_published` is cosmetic but the ordering is inverted -- the count includes lines that fail to publish.
  - **Severity: low** -- The count semantics differ slightly (lines-read vs lines-published).

### REQ-PUB-6: Serial port configuration -- PASS
- `component/nmea/gps.go:202-207`: 8 data bits, no parity, 1 stop bit, configurable baud rate.

### REQ-PUB-7: Serial port retry -- PASS
- `component/nmea/gps.go:212-237`: Retries up to `MaxRetries`, 2-second delay, context cancellation interrupts.
- **Note:** The retry is inside `runReader` goroutine, not in `Start()` directly. On failure after exhausting retries, `Start()` has already returned nil. The error is only logged (line 193), not returned to the caller.
  - **Severity: medium** -- REQ-ERROR-2 says "If serial port cannot be opened after max_retries, Start() returns the error." Currently Start() always returns nil and the serial port error is silently logged. See REQ-ERROR-2 finding below.

### REQ-PUB-8: Implement sensor.GPS -- PASS
- `component/nmea/gps.go:564`: `var _ sensor.GPS = (*GPS)(nil)` compile-time check.
- All methods implemented: Position (389), LinearVelocity (396), Accuracy (407), Fix (419), GetHeading (437), GetSatellitesUsed (444).

### REQ-PUB-9: NMEA sentence parsing -- PASS
- `component/nmea/gps.go:306-344`: Parses GGA and RMC sentences. Other sentence types are published to NATS without parsing, as required.

### REQ-PUB-10: Thread-safe state -- PASS
- `component/nmea/gps.go:62`: `stateMu sync.RWMutex` protects all parsed state. All sensor.GPS methods use `RLock`, parse uses `Lock`.

### REQ-PUB-11: Implement Readings -- PASS
- `component/nmea/gps.go:451-465`: Returns all required keys (`latitude`, `longitude`, `altitude`, `heading`, `speed_knots`, `fix`, `satellites_used`, `horizontal_accuracy`, `vertical_accuracy`).

### REQ-LOG-SVC-1: Self-registration -- PASS
- `service/logger/logger.go:25-27`: `init()` calls `registry.RegisterService("gps", "logger", New)`.

### REQ-LOG-SVC-2: Constructor behavior -- PASS
- `service/logger/logger.go:77`: Parses `gps_name`, `verbose`, extracts NATS, logger, robot name.

### REQ-LOG-SVC-3: Start method -- PASS
- `service/logger/logger.go:147`: Subscribes to NATS subject, begins logging.

### REQ-LOG-SVC-4: Message handling -- PASS (with issue)
- `service/logger/logger.go:182-216`: Unmarshals JSON, logs sentence with INFO, identifies sentence type if verbose.
- **Finding:** Line 208: `sentenceType := gpsMsg.Sentence[3:6]` -- This extracts characters at indices 3-5, which for `$GPGGA` yields `GGA`. However, for sentences like `$GNGGA` (multi-constellation) this also works. But the `$` at index 0 is not accounted for in the comment -- it works by coincidence for `$GP` and `$GN` prefixes. If a sentence starts with `!` (which the publisher allows through, per REQ-PUB-5 step 3), this extraction would be incorrect -- e.g., `!AIVDM` would yield `IVD` not a meaningful type.
  - **Severity: low** -- Only affects `!`-prefixed sentences in verbose mode, which are AIS not GPS.

### REQ-LOG-SVC-5: Implement resource.Resource -- PASS
- Name (line 142), Reconfigure (line 218), DoCommand (line 234), Close (line 260).
- DoCommand supports "ping" -> `{"response": "pong"}` and "status" -> `{"running": bool, "messages_received": uint64, "errors": uint64}`.

### REQ-TYPES-1: GPSMessage struct -- PASS
- `pkg/gps/types.go:11-15`: Correct struct with `json:"sentence"`, `json:"timestamp"`, `json:"source"` tags.

### REQ-TYPES-2: Shared package location -- PASS
- Located in `pkg/gps/types.go`. No gorai framework imports -- only `time`.

### REQ-SIM-1: Preserve existing simulator -- PASS
- `component/nmea/simulator.go:14-18`: Start position Golden Gate Bridge (37.8199 N, 122.4783 W), speed 52.14 knots, heading 90 degrees, altitude 0 meters.
- `component/nmea/simulator.go:44`: Start time 2026-01-01 00:00:00 UTC.
- Great circle navigation implemented (lines 107-124).
- 12-satellite constellation (lines 46-59).

### REQ-SIM-2: Simulator activation -- PASS
- `component/nmea/gps.go:181`: `if g.config.Device == "/dev/gps-sim"` activates simulator.

### REQ-SIM-3: Generated sentences -- PASS
- `component/nmea/simulator.go:126-137`: Generates GPGSV (every 5 seconds), GPRMC (every second), GPGGA (every second), GPGSA (every second). All with NMEA checksums via `addChecksum`.

### REQ-SIM-4: Simulator package location -- PASS
- `component/nmea/simulator.go` is in the same package as the publisher component.

### REQ-PARSE-1: GGA parsing -- PASS
- `pkg/gps/nmea.go:33-102`: Parses latitude, longitude, fix quality, satellites, HDOP, altitude.

### REQ-PARSE-2: RMC parsing -- PASS
- `pkg/gps/nmea.go:105-157`: Parses latitude, longitude, speed, heading, status.

### REQ-PARSE-3: Coordinate conversion -- PASS
- `pkg/gps/nmea.go:201-228`: Converts DDMM.MMMM to decimal degrees, negative for S/W.

### REQ-PARSE-4: Velocity conversion -- PASS
- `pkg/gps/nmea.go:160-168`: `SpeedToENU` computes east/north/up, uses 0.514444 m/s per knot.

### REQ-PARSE-5: Accuracy estimation -- PASS
- `component/nmea/gps.go:414-415`: horizontal = hdop * 5.0, vertical = hdop * 8.0.

### REQ-CONFIG-1: Publisher RDL attributes -- PASS
- `component/nmea/config.go:10-12`: device defaults to `/dev/gps-sim`, baud_rate to 9600, max_retries to 30.

### REQ-CONFIG-2: Config reads flat and nested -- PASS
- `component/nmea/config.go:32-34`: Checks `conf["attributes"]` for nested, falls back to flat conf.

### REQ-CONFIG-3: Logger RDL attributes -- PASS
- `service/logger/config.go:16-36`: Parses `gps_name` (required) and `verbose` (default false).

### REQ-CONFIG-4: Publisher validation -- PASS
- `component/nmea/config.go:75-86`: Validates baud_rate > 0, device non-empty, max_retries >= 1.

### REQ-CONFIG-5: Logger validation -- PASS
- `service/logger/config.go:40-45`: Validates gps_name non-empty.

### REQ-NATS-1: Subject convention -- PASS
- `component/nmea/gps.go:137-138`: Uses `subjects.NewBuilder(namespace).ComponentData(instanceName)` producing `gorai.<robot_id>.<component_name>.data`.

### REQ-NATS-2: Message format -- PASS
- JSON-encoded GPSMessage, one per NMEA sentence.

### REQ-NATS-3: Best-effort delivery -- PASS
- Plain `natsConn.Publish()`, no JetStream.

### REQ-METRICS-1: Publisher metrics -- FAIL (partial)
- `component/nmea/gps.go:34-47`: All three metrics defined (`gorai_gps_sentences_published_total`, `gorai_gps_publish_errors_total`, `gorai_gps_uptime_seconds`).
- **Finding:** `publishErrors` counter is defined (line 39) but NEVER incremented anywhere in the codebase. The code increments `g.errorCount.Add(1)` for internal stats but never calls `publishErrors.Inc()`. The `sentencesPublished` and `gpsUptime` counters are correctly used.
  - **Severity: high** -- Prometheus metric `gorai_gps_publish_errors_total` will always report 0 regardless of actual errors.
  - **File:** `component/nmea/gps.go:39-42` (definition) -- no corresponding `.Inc()` call anywhere.

### REQ-METRICS-2: Logger metrics -- PASS
- `service/logger/logger.go:32-40`: Both metrics defined and incremented (`messagesReceived.Inc()` at line 199, `loggerErrors.Inc()` at lines 186,195).

### REQ-METRICS-3: Registration -- PASS
- All metrics use `promauto.NewCounter`/`promauto.NewGauge` as package-level variables.

### REQ-IFACE-1: Implements resource.Resource -- PASS
- Name (line 151), Reconfigure (line 468), DoCommand (line 484), Close (line 529).

### REQ-IFACE-2: Implements sensor.GPS -- PASS
- Compile-time check at line 564.

### REQ-IFACE-3: Implements Startable -- PASS
- `Start(ctx context.Context) error` at line 156.

### REQ-IFACE-4: Implements component.Sensor (Readings) -- PASS
- `Readings(ctx context.Context) (map[string]any, error)` at line 451.

### REQ-IFACE-5: DoCommand commands -- PASS
- `component/nmea/gps.go:484-526`: "ping" (pong), "status" (running/device/lines_published/errors), "get_statistics" (lines_published/errors), "get_config" (device/baud_rate/simulator). Unknown commands return error.

### REQ-IFACE-6: Implements resource.Resource (Logger) -- PASS
- Name (line 142), Reconfigure (line 218), DoCommand (line 234), Close (line 260).

### REQ-STRUCT-1: Directory layout -- PASS (with issues, see below)
- Core structure matches: `pkg/gps/`, `component/nmea/`, `service/logger/`, `examples/robot.json`.

### REQ-STRUCT-2: No standalone binaries -- FAIL
- **Finding:** `cmd/gps-publisher/main.go` and `cmd/gps-logger/main.go` still exist. The entire `cmd/` directory should have been removed.
  - **Severity: high**
  - **Paths:** `/er/gorai-gps/cmd/gps-publisher/main.go`, `/er/gorai-gps/cmd/gps-logger/main.go`

### REQ-STRUCT-3: No container artifacts -- FAIL (partial)
- No Dockerfiles or Containerfiles found.
- **Finding:** `deploy/` directory still exists (empty). `rdl/` directory still exists (empty). `examples/native/main.go` still exists (old standalone example).
  - **Severity: high** -- `deploy/` and `rdl/` are explicitly listed for removal. `examples/native/` is old standalone code superseded by caddy-style usage.
  - **Paths:** `/er/gorai-gps/deploy/`, `/er/gorai-gps/rdl/`, `/er/gorai-gps/examples/native/main.go`

### REQ-STRUCT-4: Package boundaries -- PASS
- `pkg/gps/` has zero gorai imports (only stdlib).
- `component/nmea/` depends on gorai core, NATS, serial, Prometheus, pkg/gps.
- `service/logger/` depends on gorai core, NATS, Prometheus, pkg/gps.
- No cross-dependency between component and service packages.

### REQ-BUILD-1: Module path -- PASS
- `go.mod:1`: `module github.com/emergingrobotics/gorai-gps`

### REQ-BUILD-2: Go version -- PASS
- `go.mod:3`: `go 1.25.0`

### REQ-BUILD-3: Dependencies -- PASS
- `go.mod:5-10`: All four required dependencies present (gorai, nats.go, prometheus, serial).

### REQ-BUILD-4: Local development replace -- PASS
- `go.mod:31`: `replace github.com/emergingrobotics/gorai => ../gorai`

### REQ-BUILD-5: Makefile targets -- PASS
- `Makefile`: All required targets present: help (default), build, test, run-tests, clean, test-race, lint.

### REQ-TEST-1: NMEA parsing tests -- PASS
- `pkg/gps/nmea_test.go`: Tests for ParseGGA, ParseRMC, coordinate conversion, checksum validation.

### REQ-TEST-2: Config tests -- PASS
- `component/nmea/config_test.go`: Defaults, custom values, flat vs nested, validation errors.
- `service/logger/config_test.go`: Nested/flat, missing/empty gps_name.

### REQ-TEST-3: Simulator tests -- PASS
- `component/nmea/simulator_test.go`: Valid NMEA generation with checksum, start position verification.
- **Finding:** No test for position update math (great circle calculation). REQ-TEST-3 says "Test position update math."
  - **Severity: medium** -- Missing test coverage for `updatePosition()` great circle math.
  - **File:** `component/nmea/simulator_test.go` -- needs a test for position updates after N seconds.

### REQ-TEST-4: DoCommand tests -- PASS
- `component/nmea/gps_test.go:57-110`: ping, status, get_config, get_statistics, unknown command.
- `service/logger/logger_test.go:54-82`: ping, status, unknown command.

### REQ-TEST-5: Interface compliance tests -- PASS
- `component/nmea/gps_test.go:157-165`: `var _ resource.Resource = gps`, `var _ sensor.GPS = gps`.
- `component/nmea/gps.go:564`: `var _ sensor.GPS = (*GPS)(nil)` compile-time check.
- `service/logger/logger_test.go:102-105`: `var _ resource.Resource = svc`.

### REQ-TEST-6: GPSMessage wire compatibility -- PASS
- `pkg/gps/types_test.go:9-32`: Verifies JSON fields are "sentence", "timestamp", "source".
- `pkg/gps/types_test.go:34-61`: Round-trip marshal/unmarshal test.

### REQ-ERROR-1: Constructor errors -- PASS
- Both constructors return descriptive errors on config parse/validation failures.

### REQ-ERROR-2: Serial port errors -- FAIL
- **Finding:** `Start()` (line 156) always returns nil. The serial port opening happens in `runReader` goroutine (line 178). If serial port fails after max retries, the error is logged (line 193) but never propagated to the caller of `Start()`.
  - **Severity: high** -- The spec explicitly says "Start() returns the error" on serial port failure. Currently it silently fails.
  - **File:** `component/nmea/gps.go:156-176` (Start), `component/nmea/gps.go:192-194` (error only logged).

### REQ-ERROR-3: NATS publish errors -- PASS
- `component/nmea/gps.go:288-291`: Logs at ERROR, increments error counter, continues.

### REQ-ERROR-4: NMEA parse errors -- PASS (with note)
- `component/nmea/gps.go:317,331`: Parse errors logged at DEBUG, sentence still published.
- **Note:** The `continue` on lines 285 and 291 after marshal/publish errors means those sentences are NOT published at all if marshaling or publishing fails. The spec says malformed sentences should be "published to NATS as-is" -- but the error here is about NATS publish, not NMEA parse. The parse error path correctly does not block publishing.

### REQ-ERROR-5: No panics -- PASS
- No `panic()` or `log.Fatal()` found in any implementation file.

### REQ-LOG-1: Use log/slog -- PASS
- Both `component/nmea/gps.go` and `service/logger/logger.go` import and use `log/slog`.

### REQ-LOG-2: Log levels -- PASS
- ERROR: publish failures (line 289), serial errors (line 193), unmarshal errors (logger line 192).
- WARN: NATS unavailable (line 134), serial retry (line 226).
- INFO: Start/stop (lines 162,559), statistics (line 300).
- DEBUG: Each sentence published (line 296), parse failures (lines 318,332).

### REQ-SHUTDOWN-1: Close must stop all goroutines -- PASS
- `component/nmea/gps.go:529-561`: Cancels context, closes stopCh, waits with 5-second timeout.
- `service/logger/logger.go:260-297`: Closes stopCh, waits, unsubscribes from NATS.

### REQ-SHUTDOWN-2: sync.WaitGroup -- PASS
- Both use `sync.WaitGroup` for goroutine tracking.

### REQ-SHUTDOWN-3: Idempotent close -- PASS
- Both use `sync.Once` for close. Tests verify double-close safety.

### REQ-EXAMPLE-1: Example robot.json -- PASS
- `examples/robot.json` matches the spec exactly.

### REQ-NOT-1 through REQ-NOT-10 -- MOSTLY PASS
- REQ-NOT-1 (no standalone binaries): **FAIL** -- `cmd/` still exists. See REQ-STRUCT-2.
- REQ-NOT-2 (no container support): PASS -- no Dockerfiles/Containerfiles found, but `deploy/` dir remains (empty). See REQ-STRUCT-3.
- REQ-NOT-3 through REQ-NOT-10: PASS.

---

## Findings Summary

| # | Severity | Requirement | Finding |
|---|----------|-------------|---------|
| 1 | **high** | REQ-STRUCT-2 / REQ-NOT-1 | `cmd/gps-publisher/` and `cmd/gps-logger/` directories with old `main.go` files still exist. Must be removed. |
| 2 | **high** | REQ-STRUCT-3 | `deploy/` (empty), `rdl/` (empty), and `examples/native/main.go` still exist. Must be removed. |
| 3 | **high** | REQ-METRICS-1 | `publishErrors` Prometheus counter (`gorai_gps_publish_errors_total`) is defined at `component/nmea/gps.go:39` but never incremented. Should call `publishErrors.Inc()` alongside `g.errorCount.Add(1)` at lines 284, 290. |
| 4 | **high** | REQ-ERROR-2 | `Start()` always returns nil. Serial port errors after max retries are logged but not returned. The spec requires `Start()` to return the error. File: `component/nmea/gps.go:156-176`. |
| 5 | **medium** | REQ-PUB-7 | Serial port open retry happens in background goroutine, not in `Start()`. This means the caller of `Start()` never learns about serial failures. Related to finding #4. |
| 6 | **medium** | REQ-TEST-3 | No test for position update math (`updatePosition` great circle calculation). Only start position and valid NMEA generation are tested. File: `component/nmea/simulator_test.go`. |
| 7 | **low** | REQ-PUB-5 | `lineCount` is incremented before NATS publish (line 271), meaning it counts lines-read not lines-published. The spec says to increment after publish. |
| 8 | **low** | REQ-LOG-SVC-4 | Logger sentence type extraction (`Sentence[3:6]`) works for `$GP`/`$GN` prefixed sentences but would be incorrect for `!`-prefixed AIS sentences. Unlikely to matter in practice. |

### Old Files Still Present (pkg/gps/publisher/, pkg/gps/logger/)

| Path | Status | Note |
|------|--------|------|
| `/er/gorai-gps/pkg/gps/publisher/publisher.go` | **Exists** | Old standalone publisher. Not referenced by new code but should be removed per Phase 4 cleanup. |
| `/er/gorai-gps/pkg/gps/publisher/simulator.go` | **Exists** | Old simulator. Code was adapted into `component/nmea/simulator.go`. Should be removed. |
| `/er/gorai-gps/pkg/gps/logger/logger.go` | **Exists** | Old standalone logger. Not referenced by new code but should be removed per Phase 4 cleanup. |
| `/er/gorai-gps/cmd/gps-publisher/main.go` | **Exists** | Standalone binary entry point. Violates REQ-STRUCT-2 / REQ-NOT-1. |
| `/er/gorai-gps/cmd/gps-logger/main.go` | **Exists** | Standalone binary entry point. Violates REQ-STRUCT-2 / REQ-NOT-1. |
| `/er/gorai-gps/examples/native/main.go` | **Exists** | Old native example. Superseded by caddy-style `examples/robot.json`. |
| `/er/gorai-gps/deploy/` | **Exists (empty)** | Container deployment artifacts directory. Violates REQ-STRUCT-3. |
| `/er/gorai-gps/rdl/` | **Exists (empty)** | Old RDL directory. Should be removed per Phase 4 cleanup. |

**Severity: high** -- All of these files/directories should be deleted as part of the Phase 4 cleanup specified in the requirements (Section 19, Phase 4, step 4-5).
