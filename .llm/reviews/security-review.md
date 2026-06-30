# Security Review: gorai-gps Module

**Date:** 2026-04-12
**Scope:** All `.go` files in `/er/gorai-gps/`
**Context:** Go library module -- serial port access (go.bug.st/serial), NATS pub/sub, NMEA parsing. No HTTP, no SQL, no file I/O beyond serial.

---

## CRITICAL

(none found)

---

## HIGH

### H-1: NATS subject injection via unvalidated Namespace/RobotName (pkg/gps layer)

**Files:**
- `pkg/gps/publisher/publisher.go:101`
- `pkg/gps/logger/logger.go:95`

**Detail:** The subject is constructed with `fmt.Sprintf("%s.%s.gps.nmea", p.config.Namespace, p.config.RobotName)`. Neither `Namespace` nor `RobotName` are validated in `publisher.New()` or `logger.New()`. A caller who passes a string containing `.`, `>`, `*`, or whitespace (all NATS wildcards or control characters) can cause the publisher or subscriber to target unintended subjects, subscribe to wildcard patterns, or collide with other subjects on the NATS bus.

The `component/nmea` and `service/logger` layers correctly validate these segments against `^[a-zA-Z0-9_-]+$`, but the `pkg/gps/publisher` and `pkg/gps/logger` packages do not. Because `pkg/gps/publisher` and `pkg/gps/logger` are public APIs importable by any consumer, the validation gap is exploitable by any direct caller of those packages.

**Recommendation:** Add the same `validSubjectSegment` regex validation to `publisher.New()` and `logger.New()` for `Namespace` and `RobotName` fields before constructing the subject. Reject invalid values with an error.

---

### H-2: No NMEA checksum validation on serial data before publish

**Files:**
- `pkg/gps/publisher/publisher.go:232-263` (`readAndPublish`)
- `component/nmea/gps.go:240-304` (`readAndPublish`)

**Detail:** Sentences from the serial port are published to NATS if they start with `$` or `!`. No checksum verification is performed. The `ValidateChecksum` function exists in `pkg/gps/nmea.go:172` but is never called in the publishing path. Corrupted or tampered serial data (e.g., from a compromised UART bus, electrical noise, or a malicious device) will be forwarded verbatim to all NATS subscribers.

Downstream consumers that trust published sentences (parsing lat/lon, speed, heading) could act on corrupted data. For a robotics system this could produce incorrect navigation or position data.

**Recommendation:** Call `gpspkg.ValidateChecksum(line)` before publishing. Drop or flag sentences that fail the checksum. This also protects the `parseNMEA` path in `component/nmea/gps.go:306` from acting on corrupted data.

---

### H-3: ValidateChecksum accepts sentences with no checksum

**File:** `pkg/gps/nmea.go:178-180`

```go
if starIdx < 0 {
    return true // No checksum present, accept
}
```

**Detail:** Sentences without a `*XX` checksum suffix are treated as valid. This means a truncated or maliciously crafted sentence that omits the checksum portion bypasses integrity verification entirely. Combined with H-2 (no checksum call on publish), this further weakens data integrity if checksum validation is later added.

**Recommendation:** Return `false` for sentences without a checksum, or at minimum provide a strict-mode API (`ValidateChecksumStrict`) that rejects missing checksums. Update callers to use the strict variant for untrusted serial data.

---

## MEDIUM

### M-1: Serial port device path not validated against path traversal

**Files:**
- `component/nmea/config.go:37-39` (`ParseGPSConfig`)
- `pkg/gps/publisher/publisher.go:69-71` (`New`)
- `component/nmea/gps.go:221` / `pkg/gps/publisher/publisher.go:193` (`serial.Open`)

**Detail:** The `Device` config value is passed directly to `serial.Open()`. A value like `../../etc/shadow` or a symlink-based path is accepted if it parses as non-empty. While `serial.Open` will likely fail on non-serial files, the Go serial library does ultimately call `os.OpenFile` on the path, so there is a theoretical path-traversal risk depending on the platform and filesystem layout. The `component/nmea/config.go:Validate()` only checks for non-empty.

**Recommendation:** Validate that `Device` matches an expected pattern (e.g., must start with `/dev/` and contain no `..` segments), or use `filepath.Clean` and confirm the result is under `/dev/`.

---

### M-2: No size limit on NMEA sentences read from serial port

**Files:**
- `pkg/gps/publisher/publisher.go:122` (`bufio.NewScanner(port)`)
- `component/nmea/gps.go:198` (`bufio.NewScanner(port)`)

**Detail:** `bufio.NewScanner` uses a default maximum token size of 64 KB (`bufio.MaxScanTokenSize`). A malicious or malfunctioning serial device that sends a single line of 64 KB without a newline will cause the scanner to allocate that much memory. While 64 KB is not catastrophic, NMEA sentences should never exceed ~82 characters per the NMEA 0183 spec. Repeated oversized lines could cause memory pressure on a resource-constrained SBC.

**Recommendation:** Set a custom buffer with `scanner.Buffer(buf, maxNMEALineSize)` where `maxNMEALineSize` is ~256 bytes. Drop lines that exceed this size.

---

### M-3: Unbounded JSON deserialization in logger (pkg/gps/logger)

**File:** `pkg/gps/logger/logger.go:168`

```go
if err := json.Unmarshal(m.Data, &msg); err != nil {
```

**Detail:** The `pkg/gps/logger.handleMessage` unmarshals incoming NATS message data with no size check. A malicious NATS publisher could send a very large JSON payload causing excessive memory allocation. The `service/logger/logger.go:183` layer correctly checks `maxGPSMessageSize = 4096` before unmarshaling, but the `pkg/gps/logger` package does not.

**Recommendation:** Add a size check before `json.Unmarshal` in `pkg/gps/logger/logger.go:handleMessage`, mirroring the guard in `service/logger/logger.go:183`.

---

### M-4: Error messages expose internal details

**Files:**
- `pkg/gps/nmea.go:209` -- `fmt.Errorf("invalid coordinate %q: %w", value, err)` echoes raw coordinate input
- `component/nmea/gps.go:524` -- `fmt.Errorf("unknown command: %s", command)` echoes arbitrary user command string
- `service/logger/logger.go:257` -- `fmt.Errorf("unknown command: %s", command)` echoes arbitrary user command string

**Detail:** Error messages include user-supplied input verbatim. In `DoCommand`, the `command` string is an arbitrary `map[string]any` value from the caller. If error messages are ever surfaced in logs that reach untrusted consumers or returned over the network, this could leak internal information or enable log injection (e.g., injecting newlines or control characters into structured logs).

**Recommendation:** Truncate or sanitize user input in error messages. Use `%q` instead of `%s` to quote and escape the command string (the NMEA path already uses `%q` which is better). Limit length of reflected input.

---

### M-5: No bounds validation on parsed NMEA numeric fields

**File:** `pkg/gps/nmea.go:34-157`

**Detail:** Parsed latitude, longitude, speed, heading, altitude, HDOP, and satellite counts accept any numeric value without range checking. For example:
- Latitude can exceed +/- 90 degrees
- Longitude can exceed +/- 180 degrees
- Speed and heading can be negative
- Satellite count can be negative or unrealistically high
- HDOP can be negative

A corrupted or crafted NMEA sentence that passes field-count checks but contains out-of-range values will produce semantically invalid data that propagates through the system.

**Recommendation:** Add range validation after parsing: latitude [-90, 90], longitude [-180, 180], speed >= 0, heading [0, 360), altitude within reasonable bounds, satellites [0, max], HDOP >= 0.

---

### M-6: Reconfigure does not restart the reader with new config

**File:** `component/nmea/gps.go:468-481`

**Detail:** `Reconfigure` updates `g.config` with a new device path and baud rate, but the running reader goroutine continues using the old serial port or simulator. The new config is stored but never applied until the next full restart. If the old device was `/dev/gps-sim` and the new config specifies a real device, the component silently continues in simulation mode. This is not strictly a security issue, but it means a security-relevant config change (switching from simulator to real hardware) does not take effect.

**Recommendation:** Either restart the reader on reconfigure, or return an error indicating that reconfiguration of device/baud_rate requires a restart.

---

## LOW

### L-1: log.Fatalf in cmd/ binaries exposes internal error text

**Files:**
- `cmd/gps-publisher/main.go:48,59`
- `cmd/gps-logger/main.go:45,55`
- `examples/native/main.go:49,69`

**Detail:** `log.Fatalf("Error: %v", err)` prints the full error chain to stderr. On an embedded system this is typically fine (no untrusted consumers of stderr), but if these binaries are ever wrapped in a service that exposes logs externally, internal error details (file paths, NATS connection strings) would leak.

**Severity rationale:** Low because these are standalone binaries where stderr is inherently local.

---

### L-2: Duplicate GPSMessage type definition

**Files:**
- `pkg/gps/types.go:10-15` (canonical)
- `pkg/gps/publisher/publisher.go:33-37` (duplicate)
- `pkg/gps/logger/logger.go:33-37` (duplicate)

**Detail:** `GPSMessage` is defined in three places. If the definitions drift (e.g., one adds a field the others lack), JSON marshaling/unmarshaling between publisher and logger could silently drop or ignore fields. This is more of a correctness/maintenance risk than a direct security issue, but silent field dropping could mask tampered or unexpected data.

**Recommendation:** Remove the duplicate definitions in `pkg/gps/publisher` and `pkg/gps/logger` and import from `pkg/gps/types.go`.

---

### L-3: Statistics counters not atomic in publisher.Publisher

**File:** `pkg/gps/publisher/publisher.go:46-47`

```go
lineCount  int64
errorCount int64
```

**Detail:** `lineCount` and `errorCount` are incremented with `p.lineCount++` (non-atomic) in `readAndPublish` and read in `GetStatistics`. Since `readAndPublish` runs in a single goroutine this is currently safe, but if the publisher is ever used concurrently, this is a data race. The `component/nmea/gps.go` layer correctly uses `atomic.Int64`.

**Recommendation:** Use `atomic.Int64` or `sync/atomic` operations, matching the pattern in `component/nmea/gps.go`.

---

### L-4: No NATS TLS/auth configuration option

**Files:**
- `pkg/gps/publisher/publisher.go:142` (`nats.Connect`)
- `pkg/gps/logger/logger.go:134` (`nats.Connect`)

**Detail:** NATS connections are established with no TLS, no authentication token, no credentials file options. The connection URL is the only configurable parameter. In a production or multi-tenant environment, NATS should use TLS and authentication to prevent unauthorized publish/subscribe.

**Recommendation:** Add config options for NATS TLS (`nats.Secure`, `nats.RootCAs`, `nats.ClientCert`) and auth (`nats.Token`, `nats.UserCredentials`). At minimum, document this limitation.

---

### L-5: Verbose logger accesses sentence with fixed offset (potential panic)

**File:** `pkg/gps/logger/logger.go:187-188`

```go
if l.config.Verbose && len(msg.Sentence) >= 6 {
    sentenceType := msg.Sentence[3:6]
```

**Detail:** The length check (`>= 6`) prevents out-of-bounds access, so this is safe. However, if `Sentence` is a non-NMEA string (e.g., arbitrary JSON text from a malicious publisher), the extracted "type" will be meaningless and could match a description key unexpectedly. The `service/logger/logger.go:207-210` has the same pattern with the additional guard of trimming at comma, which is slightly better.

**Recommendation:** No immediate action needed; the length guard prevents panics. For defense-in-depth, validate that the sentence starts with `$` before extracting the type.

---

## NO ISSUES FOUND

- **Credentials in code:** No API keys, passwords, tokens, or secrets found in any source file.
- **Panic risk from nil dereference:** Config nil checks are present in constructors. Scanner nil is guarded. NATS connection nil is checked before publish.
- **Race conditions in component layer:** `component/nmea/gps.go` and `service/logger/logger.go` use proper `sync.RWMutex` and `atomic` types for concurrent access.
- **Dependency security:** Dependencies (nats.go, go.bug.st/serial, prometheus client) are well-maintained libraries with no known critical CVEs as of review date.

---

## Summary by Severity

| Severity | Count | IDs |
|----------|-------|-----|
| Critical | 0 | -- |
| High     | 3 | H-1, H-2, H-3 |
| Medium   | 6 | M-1, M-2, M-3, M-4, M-5, M-6 |
| Low      | 5 | L-1, L-2, L-3, L-4, L-5 |

**Top priority fixes:** H-1 (subject injection in pkg layer), H-2 (checksum validation on publish), H-3 (strict checksum mode).
