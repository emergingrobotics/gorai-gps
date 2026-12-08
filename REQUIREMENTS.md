# gorai-gps Module Requirements

**Version:** 2.0
**Date:** 2026-04-12
**Status:** Active
**Supersedes:** Original library-only gorai-gps

> **North star: [../gorai/VISION.md](../gorai/VISION.md)** — capabilities over NATS (NCP) and the Composite Robot. A GPS receiver is a sensor, and in NCP terms a sensor is a **resource** (read-only): `gorai-gps` is a capability node that exposes a GPS resource over NATS — a position/fix `state` snapshot (request/reply), a `data` stream (pub/sub), and fix `event`s — typed by a JSON Schema and discoverable in the mesh catalog. Because capabilities are addressed by name over the mesh, the GPS may physically live on one platform (a mast, a base station, an aerial scout) while serving a Composite Robot whose other capabilities live elsewhere.

---

## Document Index

| Section | What It Covers | When to Read |
|---------|---------------|--------------|
| [1. Purpose](#1-purpose) | What this module is and why it needs to change | Understanding the project |
| [2. Architecture](#2-architecture) | Caddy-style module structure, two components | Understanding the design |
| [3. GPS Publisher Component](#3-gps-publisher-component) | NMEA reader, serial port, simulator, NATS publishing | Implementing the publisher |
| [4. GPS Logger Service](#4-gps-logger-service) | NATS subscriber, sentence logging, custom handlers | Implementing the logger |
| [5. Shared Types](#5-shared-types) | GPSMessage struct, NMEA constants | Implementing message types |
| [6. GPS Simulator](#6-gps-simulator) | Built-in NMEA sentence generator | Implementing the simulator |
| [7. NMEA Parsing](#7-nmea-parsing) | Sentence parsing for the sensor.GPS interface | Implementing parsed data |
| [8. Configuration](#8-configuration) | RDL attributes, defaults, validation | Implementing config parsing |
| [9. NATS Subjects](#9-nats-subjects) | Subject naming, message format | Implementing NATS integration |
| [9A. NCP Resource Surface and Mesh Registration](#9a-ncp-resource-surface-and-mesh-registration) | state/data/event subjects, mesh catalog, schema, composability | Implementing the capability surface |
| [10. Metrics (VictoriaMetrics)](#10-metrics-victoriametrics) | Metric names, types | Implementing observability |
| [11. Component Interfaces](#11-component-interfaces) | resource.Resource, sensor.GPS, Startable | Implementing framework interfaces |
| [12. Module Structure](#12-module-structure) | Directory layout, packages | Setting up the project |
| [13. Build and Test](#13-build-and-test) | Makefile, go.mod, test requirements | Setting up build infrastructure |
| [14. Error Handling](#14-error-handling) | Error categories, propagation | Implementing error paths |
| [15. Logging](#15-logging) | Log levels, structured fields | Implementing logging |
| [16. Graceful Shutdown](#16-graceful-shutdown) | Stop signals, drain, cleanup | Implementing lifecycle |
| [17. Example RDL](#17-example-rdl) | Complete robot.json excerpts | Testing and documentation |
| [18. What NOT to Build](#18-what-not-to-build) | Explicit anti-requirements | Avoiding scope creep |
| [19. Implementation Phases](#19-implementation-phases) | Ordered work plan | Planning and sequencing work |

---

## 1. Purpose

### 1.1 What This Module Is

`gorai-gps` is a gorai module providing GPS/GNSS functionality through two registerable components:

1. **GPS Publisher** (component, type `gps`, model `nmea`) -- Reads NMEA 0183 sentences from a serial port (or built-in simulator), publishes raw sentences to NATS, and parses NMEA data to implement the `sensor.GPS` interface (Position, Velocity, Heading, Fix, Satellites).

2. **GPS Logger** (service, type `gps`, model `logger`) -- Subscribes to GPS NMEA subjects on NATS, logs sentences, and optionally identifies sentence types.

### 1.2 What Must Change

The existing gorai-gps module is a **standalone Go library** with its own NATS connection management, retry logic, and lifecycle. It does NOT integrate with the gorai framework's registry, resource interfaces, or dependency injection.

This rewrite converts gorai-gps to the **caddy-style module pattern**:
- Self-registration via `init()` calling `registry.RegisterComponent()` / `registry.RegisterService()`
- Configuration via RDL attributes (not library Config structs)
- NATS connection injected via `registry.Dependencies` (not self-managed)
- Lifecycle managed by the framework (Start/Close, not blocking Start)
- Implements `resource.Resource` and `sensor.GPS` interfaces
- No containers, no Dockerfiles, no standalone binaries

### 1.3 What Stays The Same

- The GPS simulator (great circle navigation, Golden Gate Bridge start, NMEA sentence generation)
- The NMEA sentence format and checksum calculation
- The GPSMessage JSON wire format (`sentence`, `timestamp`, `source` fields)
- Serial port access via `go.bug.st/serial`
- Support for `/dev/gps-sim` magic path to activate the simulator

### 1.4 Existing Code to Preserve

The following existing code MUST be preserved and adapted (not rewritten from scratch):
- `pkg/gps/publisher/simulator.go` -- The entire simulator (Simulator struct, NMEA generation, great circle math, satellite constellation)
- `pkg/gps/publisher/publisher.go` -- The NMEA reading and publishing logic (readAndPublish, serial port opening, NMEA validation)
- `pkg/gps/logger/logger.go` -- The NATS subscription and sentence type identification logic

---

## 2. Architecture

### 2.1 Module Overview

`gorai-gps` is a single Go module (`github.com/emergingrobotics/gorai-gps`) containing:

| Registration | Registry Subtype | Registry Model | Kind | Purpose |
|-------------|-----------------|----------------|------|---------|
| Component | `gps` | `nmea` | component | Reads NMEA from serial/simulator, publishes to NATS, implements sensor.GPS |
| Service | `gps` | `logger` | service | Subscribes to GPS NATS subject, logs sentences |

### 2.2 Data Flow

```
Serial Port / Simulator
    |
    | NMEA sentences (line by line)
    v
[GPS Publisher Component]  -- NCP resource (sensor), registered in the mesh catalog
    |
    | 1. Parse NMEA -> update internal position/velocity/heading state
    | 2. JSON marshal GPSMessage
    | 3. Publish raw sentences to NATS (data stream)
    | 4. Serve GPSReading snapshot on request (state)
    | 5. Publish fix-change events (event)
    v
NATS subjects: gorai.<robot_id>.<component_name>.{state, data, event}
    |
    | reachable BY NAME across the mesh / leaf nodes
    | (consumers may run on other physical platforms)
    v
[GPS Logger Service] / any agent  -- discovers via mesh, subscribes, reads state
```

### 2.3 Caddy Model Compliance

- **Self-registration via init():** Both register in their package `init()` functions.
- **No containers:** No Dockerfile, no Containerfile, no container image references.
- **Blank import manifest:** Users add `_ "github.com/emergingrobotics/gorai-gps/component/nmea"` to their `main.go`.
- **RDL configuration:** All config is in `robot.json` under `components`/`services`.
- **Single binary:** Compiles into the user's robot binary.
- **Framework NATS:** Uses the NATS connection from `registry.Dependencies`, does NOT create its own.

---

## 3. GPS Publisher Component

### 3.1 Registration

```
Subtype: "gps"
Model:   "nmea"
```

**REQ-PUB-1: Self-registration.**
The publisher package MUST call `registry.RegisterComponent("gps", "nmea", New)` in an `init()` function.

### 3.2 Constructor

**REQ-PUB-2: Constructor signature.**
The `New` function MUST match `registry.Constructor`.

**REQ-PUB-3: Constructor behavior.**
The constructor MUST:
1. Parse and validate configuration from `conf` (device, baud_rate).
2. Extract the NATS connection from `deps` (key: `"nats"`).
3. Extract the logger from `deps` (key: `"logger"`), fallback to `slog.Default()`.
4. Extract the robot name from `conf` (`"robot_name"`, `"robot_id"`, or `"namespace"`).
5. Build the NATS subject using the gorai subject convention.
6. Return the component instance. The constructor MUST NOT start background goroutines.

### 3.3 Lifecycle

**REQ-PUB-4: Start method.**
The component MUST implement `Start(ctx context.Context) error` that:
1. Determines whether to use the simulator (`/dev/gps-sim`) or a real serial port.
2. Opens the serial port (with retry logic) or creates the simulator.
3. Starts a background goroutine that reads NMEA sentences and publishes to NATS.
4. Returns nil on success.

**REQ-PUB-5: NMEA reading loop.**
The reading goroutine MUST:
1. Read lines from the serial port or simulator scanner.
2. Trim whitespace, skip empty lines.
3. Skip lines not starting with `$` or `!` (non-NMEA).
4. Parse the NMEA sentence to update internal GPS state (position, velocity, heading, fix, satellites).
5. Construct a `GPSMessage` with the raw sentence, UTC timestamp, and source device name.
6. JSON-marshal and publish to the NATS subject.
7. Increment the lines-published counter.
8. Log errors at ERROR level but continue operating.
9. Stop cleanly when the context is cancelled or the stop channel is closed.

**REQ-PUB-6: Serial port configuration.**
Serial port settings: 8 data bits, no parity, 1 stop bit. Baud rate configurable (default 9600).

**REQ-PUB-7: Serial port retry.**
Serial port opening MUST retry up to `max_retries` times (default 30) with a 2-second delay between attempts. Context cancellation MUST interrupt the retry loop.

### 3.4 sensor.GPS Interface

**REQ-PUB-8: Implement sensor.GPS.**
The GPS publisher component MUST implement the `sensor.GPS` interface from `gorai/components/sensor`:

| Method | Description |
|--------|-------------|
| `Position(ctx) (lat, lng, alt float64, err error)` | Returns latest parsed latitude, longitude (degrees), altitude (meters) |
| `LinearVelocity(ctx) (x, y, z float64, err error)` | Returns velocity in m/s (x=east, y=north, z=up; derived from GPRMC speed and heading) |
| `Accuracy(ctx) (horizontal, vertical float64, err error)` | Returns HDOP-based accuracy estimate in meters |
| `Fix(ctx) (FixType, error)` | Returns fix type from GPGGA quality field |
| `GetHeading(ctx) (float64, error)` | Returns course over ground in degrees from GPRMC |
| `GetSatellitesUsed(ctx) (int, error)` | Returns satellite count from GPGGA |

**REQ-PUB-9: NMEA sentence parsing.**
The component MUST parse the following NMEA sentences to update its internal state:
- **$GPGGA**: latitude, longitude, fix quality, satellite count, HDOP, altitude
- **$GPRMC**: latitude, longitude, speed (knots), heading (degrees), date/time, status (valid/invalid)

Other sentence types ($GPGSA, $GPGSV, $GPVTG, $GPGLL, $GPZDA) MUST be published to NATS but do NOT need to be parsed for internal state. Parsing them is optional.

**REQ-PUB-10: Thread-safe state.**
All parsed GPS state (position, velocity, heading, fix, satellites) MUST be protected by `sync.RWMutex` for concurrent access by the sensor.GPS interface methods and the NATS publishing goroutine.

### 3.5 Readings Interface

**REQ-PUB-11: Implement component.Sensor (Readings).**
The GPS component MUST implement the `Readings(ctx) (map[string]any, error)` method returning:
```go
map[string]any{
    "latitude":            float64,
    "longitude":           float64,
    "altitude":            float64,
    "heading":             float64,
    "speed_knots":         float64,
    "fix":                 int,
    "satellites_used":     int,
    "horizontal_accuracy": float64,
    "vertical_accuracy":   float64,
}
```

---

## 4. GPS Logger Service

### 4.1 Registration

```
Subtype: "gps"
Model:   "logger"
```

**REQ-LOG-SVC-1: Self-registration.**
The logger package MUST call `registry.RegisterService("gps", "logger", New)` in an `init()` function.

### 4.2 Constructor

**REQ-LOG-SVC-2: Constructor behavior.**
The constructor MUST parse `gps_name` (the name of the GPS component to subscribe to) and `verbose` (boolean, default false) from config. Extract NATS, logger, robot name from deps/conf.

### 4.3 Lifecycle

**REQ-LOG-SVC-3: Start method.**
On Start, the logger MUST subscribe to the GPS component's NATS data subject and begin logging received sentences.

**REQ-LOG-SVC-4: Message handling.**
For each received message:
1. Unmarshal the JSON `GPSMessage`.
2. Log the sentence with timestamp and source at INFO level.
3. If verbose mode is enabled, identify and log the sentence type (GGA, RMC, GSA, GSV, VTG, GLL, ZDA).
4. Increment the messages-received counter.
5. Log unmarshal errors at ERROR level and continue.

### 4.4 resource.Resource

**REQ-LOG-SVC-5: Implement resource.Resource.**
The logger MUST implement Name, Reconfigure, DoCommand, Close.

DoCommand MUST support:
- `"ping"` -> `{"response": "pong"}`
- `"status"` -> `{"running": bool, "messages_received": uint64, "errors": uint64}`

---

## 5. Shared Types

### 5.1 GPSMessage

**REQ-TYPES-1: GPSMessage struct.**
The module MUST define a shared `GPSMessage` struct in `pkg/goraitime/` -- actually `pkg/gps/types.go`:

```go
type GPSMessage struct {
    Sentence  string    `json:"sentence"`
    Timestamp time.Time `json:"timestamp"`
    Source    string    `json:"source"`
}
```

This struct is wire-compatible with the existing `publisher.GPSMessage` and `logger.GPSMessage`.

**REQ-TYPES-2: Shared package location.**
The `GPSMessage` MUST live in `pkg/gps/types.go` with zero gorai framework dependencies.

---

## 6. GPS Simulator

**REQ-SIM-1: Preserve existing simulator.**
The GPS simulator MUST be preserved with identical behavior:
- Start position: Golden Gate Bridge (37.8199 N, 122.4783 W)
- Speed: 52.14 knots (60 mph)
- Heading: 90 degrees (due east)
- Altitude: 0 meters
- Start time: 2026-01-01 00:00:00 UTC
- Great circle navigation for position updates
- 12-satellite constellation with realistic PRN/elevation/azimuth values

**REQ-SIM-2: Simulator activation.**
The simulator MUST be activated when the `device` config attribute is set to `/dev/gps-sim`.

**REQ-SIM-3: Generated sentences.**
The simulator MUST generate per second:
- GPGSV sentences (every 5 seconds, max 4 satellites per message)
- GPRMC sentence (every second)
- GPGGA sentence (every second)
- GPGSA sentence (every second)

All with valid NMEA checksums.

**REQ-SIM-4: Simulator package location.**
The simulator code MUST remain in the same package as the publisher component so it can be used directly without export boundaries.

---

## 7. NMEA Parsing

**REQ-PARSE-1: GGA parsing.**
Parse `$GPGGA` sentences to extract:
- Latitude and longitude (convert DDMM.MMMM to decimal degrees)
- Fix quality (0=none, 1=GPS, 2=DGPS)
- Number of satellites
- HDOP (horizontal dilution of precision)
- Altitude in meters

**REQ-PARSE-2: RMC parsing.**
Parse `$GPRMC` sentences to extract:
- Latitude and longitude (convert DDMM.MMMM to decimal degrees)
- Speed over ground in knots
- Course over ground in degrees
- Status (A=valid, V=invalid)
- Date and time

**REQ-PARSE-3: Coordinate conversion.**
NMEA coordinates MUST be converted from `DDMM.MMMM` format to decimal degrees:
- Latitude: `degrees + (minutes / 60)`, negative for South
- Longitude: `degrees + (minutes / 60)`, negative for West

**REQ-PARSE-4: Velocity conversion.**
Speed from GPRMC (knots) and heading MUST be converted to ENU velocity (m/s):
- x (east) = speed_ms * sin(heading_rad)
- y (north) = speed_ms * cos(heading_rad)
- z (up) = 0
- 1 knot = 0.514444 m/s

**REQ-PARSE-5: Accuracy estimation.**
Horizontal accuracy MUST be estimated from HDOP: `accuracy_meters = hdop * 5.0` (typical GPS CEP multiplier). Vertical accuracy estimated as `hdop * 8.0`.

---

## 8. Configuration

### 8.1 GPS Publisher Configuration

**REQ-CONFIG-1: Publisher RDL attributes.**

| Attribute | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `device` | string | No | `/dev/gps-sim` | Serial device path or `/dev/gps-sim` for simulator |
| `baud_rate` | integer | No | `9600` | Serial baud rate |
| `max_retries` | integer | No | `30` | Serial port open retry count |

**REQ-CONFIG-2: Config reads flat and nested.**
Config parsing MUST check both `conf["device"]` (flat, framework-injected) and `conf["attributes"]["device"]` (nested, from RDL JSON).

### 8.2 GPS Logger Configuration

**REQ-CONFIG-3: Logger RDL attributes.**

| Attribute | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `gps_name` | string | Yes | (none) | Name of the GPS component to subscribe to |
| `verbose` | boolean | No | `false` | Log sentence type identification |

### 8.3 Config Validation

**REQ-CONFIG-4: Publisher validation.**
- `baud_rate` must be > 0 if specified
- `device` must be non-empty
- `max_retries` must be >= 1

**REQ-CONFIG-5: Logger validation.**
- `gps_name` must be non-empty

---

## 9. NATS Subjects

**REQ-NATS-1: Subject convention.**
The GPS publisher MUST publish to: `gorai.<robot_id>.<component_name>.data`

Use the `subjects.Builder` from `pkg/subjects`.

**REQ-NATS-2: Message format.**
Messages are JSON-encoded `GPSMessage` structs. One message per NMEA sentence.

**REQ-NATS-3: Best-effort delivery.**
Plain NATS publish, no JetStream. GPS data is continuous and ephemeral.

---

## 9A. NCP Resource Surface and Mesh Registration

A GPS receiver is a sensor, and under NCP (the NATS Capability Protocol, see [../gorai/VISION.md](../gorai/VISION.md)) a sensor is a **resource** — read-only. The GPS publisher component is therefore a capability node that exposes a GPS *resource* over NATS, discoverable in the mesh and typed by a JSON Schema. This section adds the resource surface and mesh registration on top of the raw NMEA `data` stream defined in section 9. It introduces no new hardware capability; it exposes the existing parsed GPS state (section 3.4) as a typed, discoverable NCP resource.

### 9A.1 Resource Subject Surface

The component MUST expose the GPS resource using the three NCP read-only subjects, all built from `subjects.Builder` (`pkg/subjects`) under `gorai.<robot_id>.<component_name>.<suffix>`.

**REQ-NCP-1: State snapshot via request/reply.**
The component MUST serve a current-fix snapshot on the `state` subject (`Builder.ComponentState(name)`, i.e. `gorai.<robot_id>.<component_name>.state`) using NATS request/reply. A request (empty body) MUST be answered with the latest parsed GPS reading as a JSON `GPSReading` (see REQ-NCP-5), reflecting the same internal state read by the `sensor.GPS` methods. This is the NCP equivalent of an MCP resource read.

**REQ-NCP-2: Data stream via pub/sub.**
The component MUST continue to publish a live fix stream on the `data` subject (`gorai.<robot_id>.<component_name>.data`). The existing raw-`GPSMessage`-per-NMEA-sentence stream (REQ-NATS-1, REQ-NATS-2) is preserved unchanged. The `data` subject is the NCP live resource stream.

**REQ-NCP-3: Events via pub/sub.**
The component MUST publish fix-state-change events (fire-and-forget) on the `event` subject (`gorai.<robot_id>.<component_name>.event`) for fix transitions only — fix acquired, fix lost, and fix-quality change (None ↔ GPS ↔ DGPS). Events MUST NOT be emitted per sentence. Each event is a JSON object with at least `{"type": string, "fix": int, "timestamp": time.Time}`. This is the NCP equivalent of an MCP notification.

### 9A.2 Mesh Registration and Discovery

**REQ-NCP-4: Register in the mesh catalog.**
On Start, the component MUST register itself in the mesh using `pkg/mesh` so an agent or service can discover the GPS by name without prior configuration:
1. A `mesh.ServiceDescriptor` with `Type = TypeComponent`, `Subtype = "gps"`, `Model = "nmea"`, the configured `RobotID`, the component `Name`, and `Publishes` listing the `data` and `event` subjects. The descriptor MUST be heartbeated and reaped on silence per the mesh client contract.
2. One `mesh.ChannelDescriptor` per exposed subject:
   - `state`: `Direction = DirectionReqRep`, `QoS = QoSBestEffort`, sample rate `"on-demand"`.
   - `data`: `Direction = DirectionPub`, `QoS = QoSBestEffort`, sample rate `"1Hz"`.
   - `event`: `Direction = DirectionPub`, `QoS = QoSBestEffort`, sample rate `"on-change"`.
   Each MUST reference the `gorai.sensor.GPSReading` schema key.
3. A `mesh.SchemaDescriptor` registering the `gorai.sensor.GPSReading` JSON Schema (REQ-NCP-5) under `Format = SchemaFormatJSON`.

Deregistration MUST occur on Close.

**REQ-NCP-5: GPSReading schema.**
The component MUST define and register a JSON Schema named `gorai.sensor.GPSReading` typing the payload returned on `state` and (where applicable) carried on `data`. Its fields MUST match the existing `Readings()` map (REQ-PUB-11): `latitude`, `longitude`, `altitude`, `heading`, `speed_knots`, `fix`, `satellites_used`, `horizontal_accuracy`, `vertical_accuracy`, plus a `timestamp`. The Go type backing this schema MUST live in `pkg/gps/` alongside `GPSMessage` and carry zero gorai framework dependencies.

### 9A.3 Location Transparency and Composability

**REQ-NCP-6: Location-transparent capability of a Composite Robot.**
The GPS resource MUST be usable as a capability of a Composite Robot that spans multiple physical platforms. The component MUST address every subject solely by `robot_id` and component `name` (never by host or transport), so the GPS may run on one platform (e.g. a sensor mast or a base station) while its consumers — agents and services such as the GPS Logger — run elsewhere and reach it by name through the mesh and NATS leaf nodes. The component MUST NOT assume it shares a process, host, or embedded NATS server with its consumers, and MUST NOT require any consumer to be co-located.

---

## 10. Metrics (VictoriaMetrics)

**REQ-METRICS-1: Publisher metrics.**

| Metric Name | Type | Description |
|-------------|------|-------------|
| `gorai_gps_sentences_published_total` | Counter | Total NMEA sentences published |
| `gorai_gps_publish_errors_total` | Counter | Total publish/parse errors |
| `gorai_gps_uptime_seconds` | Gauge | Seconds since started |

**REQ-METRICS-2: Logger metrics.**

| Metric Name | Type | Description |
|-------------|------|-------------|
| `gorai_gps_logger_messages_received_total` | Counter | Total messages received |
| `gorai_gps_logger_errors_total` | Counter | Total unmarshal errors |

**REQ-METRICS-3: Registration and export.**
All metrics via `github.com/VictoriaMetrics/metrics` as package-level variables,
and **pushed** to VictoriaMetrics (no `/metrics` scrape endpoint) when a
`victoria_metrics_url` attribute is configured. See
[../gorai-docs/observability-victoriametrics.md](../gorai-docs/observability-victoriametrics.md).

---

## 11. Component Interfaces

### 11.1 GPS Publisher

**REQ-IFACE-1: Implements resource.Resource.**
Name, Reconfigure, DoCommand, Close.

**REQ-IFACE-2: Implements sensor.GPS.**
Position, LinearVelocity, Accuracy, Fix, GetHeading, GetSatellitesUsed.

**REQ-IFACE-3: Implements Startable.**
`Start(ctx context.Context) error` -- called by the framework after construction.

**REQ-IFACE-4: Implements component.Sensor (Readings).**
`Readings(ctx context.Context) (map[string]any, error)`

**REQ-IFACE-5: DoCommand commands.**

| Command | Response |
|---------|----------|
| `"ping"` | `{"response": "pong"}` |
| `"status"` | `{"running": bool, "device": string, "lines_published": int64, "errors": int64}` |
| `"get_statistics"` | `{"lines_published": int64, "errors": int64}` |
| `"get_config"` | `{"device": string, "baud_rate": int, "simulator": bool}` |

### 11.2 GPS Logger

**REQ-IFACE-6: Implements resource.Resource.**
Name, Reconfigure, DoCommand, Close.

---

## 12. Module Structure

**REQ-STRUCT-1: Directory layout.**

```
gorai-gps/
+-- REQUIREMENTS.md
+-- README.md
+-- CLAUDE.md
+-- Makefile
+-- go.mod
+-- go.sum
+-- .gitignore
+-- pkg/
|   +-- gps/
|       +-- types.go              # GPSMessage, shared constants
|       +-- types_test.go
|       +-- nmea.go               # NMEA parsing functions
|       +-- nmea_test.go
+-- component/
|   +-- nmea/
|       +-- gps.go                # GPS component + init() registration
|       +-- config.go             # Config parsing and validation
|       +-- simulator.go          # GPS simulator (preserved from existing)
|       +-- gps_test.go
|       +-- config_test.go
|       +-- simulator_test.go
+-- service/
|   +-- logger/
|       +-- logger.go             # GPS logger service + init() registration
|       +-- config.go             # Config parsing and validation
|       +-- logger_test.go
|       +-- config_test.go
+-- examples/
    +-- robot.json                # Example RDL with GPS + logger
```

**REQ-STRUCT-2: No standalone binaries.**
No `cmd/` directory. The old `cmd/gps-publisher/` and `cmd/gps-logger/` MUST be removed.

**REQ-STRUCT-3: No container artifacts.**
No Dockerfiles, Containerfiles, deploy/ directory, or K8s YAML.

**REQ-STRUCT-4: Package boundaries.**
- `pkg/gps/`: Zero gorai dependencies. GPSMessage type and NMEA parsing.
- `component/nmea/`: Depends on gorai core, NATS, serial, VictoriaMetrics/metrics, pkg/gps, pkg/metricspush.
- `service/logger/`: Depends on gorai core, NATS, VictoriaMetrics/metrics, pkg/gps, pkg/metricspush.
- `component/nmea/` and `service/logger/` MUST NOT depend on each other.

---

## 13. Build and Test

**REQ-BUILD-1: Module path.**
`github.com/emergingrobotics/gorai-gps` (preserving existing path).

**REQ-BUILD-2: Go version.**
Go 1.25.0 (matching gorai core).

**REQ-BUILD-3: Dependencies.**
- `github.com/emergingrobotics/gorai` (core framework)
- `github.com/nats-io/nats.go` (NATS client)
- `github.com/VictoriaMetrics/metrics` (metrics, pushed to VictoriaMetrics)
- `go.bug.st/serial` (serial port access)

**REQ-BUILD-4: Local development replace.**
```
replace github.com/emergingrobotics/gorai => ../gorai
```

**REQ-BUILD-5: Makefile targets.**

| Target | Description |
|--------|-------------|
| `help` | Print available targets (default) |
| `build` | Verify the module compiles (`go build ./...`) |
| `test` | Run all unit tests |
| `run-tests` | Alias for test |
| `clean` | Remove build artifacts |
| `test-race` | Run tests with race detector |
| `lint` | Run `go vet ./...` |

### 13.1 Test Requirements

**REQ-TEST-1: NMEA parsing tests.**
Tests for ParseGGA, ParseRMC, coordinate conversion, checksum validation.

**REQ-TEST-2: Config tests.**
Both publisher and logger configs: defaults, overrides, validation errors, flat vs nested attributes.

**REQ-TEST-3: Simulator tests.**
Test that the simulator generates valid NMEA sentences with correct checksums. Test position update math.

**REQ-TEST-4: DoCommand tests.**
All commands return expected responses; unknown commands return errors.

**REQ-TEST-5: Interface compliance tests.**
Compile-time verification: `var _ sensor.GPS = (*GPS)(nil)`

**REQ-TEST-6: GPSMessage wire compatibility.**
Verify JSON field names match the existing format (`sentence`, `timestamp`, `source`).

---

## 14. Error Handling

**REQ-ERROR-1: Constructor errors.**
Config parsing or validation failures return descriptive errors.

**REQ-ERROR-2: Serial port errors.**
If serial port cannot be opened after max_retries, Start() returns the error.

**REQ-ERROR-3: NATS publish errors.**
Log at ERROR level, increment error counter, continue operating.

**REQ-ERROR-4: NMEA parse errors.**
Malformed sentences are published to NATS as-is (raw sentence still useful) but do NOT update parsed GPS state. Log at DEBUG level.

**REQ-ERROR-5: No panics.**
No `panic()` or `log.Fatal()` anywhere.

---

## 15. Logging

**REQ-LOG-1: Use `log/slog`.**
Both component and service MUST use `log/slog`.

**REQ-LOG-2: Log levels.**

| Level | When |
|-------|------|
| ERROR | NATS publish failures, serial port errors, unmarshal errors |
| WARN | NATS unavailable at construction, serial port retry |
| INFO | Start, stop, periodic statistics (every 100 sentences or 10 seconds) |
| DEBUG | Each NMEA sentence published, parse failures on individual sentences |

---

## 16. Graceful Shutdown

**REQ-SHUTDOWN-1: Close must stop all goroutines.**
Close MUST cancel the reading goroutine, close the serial port, unsubscribe from NATS (logger), and wait for goroutines with a 5-second timeout.

**REQ-SHUTDOWN-2: sync.WaitGroup for goroutine tracking.**
Use `sync.WaitGroup` to track all background goroutines.

**REQ-SHUTDOWN-3: Idempotent close.**
Close MUST be safe to call multiple times via `sync.Once`.

---

## 17. Example RDL

**REQ-EXAMPLE-1: Example robot.json.**

```json
{
  "version": "2",
  "robot": {
    "name": "gps-tracker"
  },
  "nats": {
    "embedded": true
  },
  "components": [
    {
      "name": "main-gps",
      "type": "gps",
      "model": "nmea",
      "attributes": {
        "device": "/dev/gps-sim",
        "baud_rate": 9600
      }
    }
  ],
  "services": [
    {
      "name": "gps-log",
      "type": "gps",
      "model": "logger",
      "depends_on": ["main-gps"],
      "attributes": {
        "gps_name": "main-gps",
        "verbose": true
      }
    }
  ]
}
```

### 17.2 User's main.go

```go
package main

import (
    "github.com/emergingrobotics/gorai/pkg/gorai"

    _ "github.com/emergingrobotics/gorai-gps/component/nmea"
    _ "github.com/emergingrobotics/gorai-gps/service/logger"
)

func main() {
    gorai.Run()
}
```

---

## 18. What NOT to Build

**REQ-NOT-1: No standalone binaries.** No `cmd/` directory.
**REQ-NOT-2: No container support.** No Dockerfiles, no K8s YAML.
**REQ-NOT-3: No JetStream.** GPS data is ephemeral.
**REQ-NOT-4: No gpsd integration.** NMEA serial only.
**REQ-NOT-5: No UBX protocol.** NMEA 0183 only.
**REQ-NOT-6: No RTCM corrections.** Standard GPS only.
**REQ-NOT-7: No geofencing.** Not in scope.
**REQ-NOT-8: No waypoint navigation.** Not in scope.
**REQ-NOT-9: No web UI.** No dashboard additions.
**REQ-NOT-10: No own NATS connection management.** Use the framework-injected connection.

---

## 19. Implementation Phases

### Phase 1: Types, NMEA Parsing, and Build Infrastructure

1. Create `go.mod` with correct module path, Go version, and dependencies.
2. Create `.gitignore`, `Makefile`.
3. Create `pkg/gps/types.go` with `GPSMessage` struct and the `GPSReading` type backing the `gorai.sensor.GPSReading` schema (REQ-NCP-5), both with zero gorai dependencies.
4. Create `pkg/gps/nmea.go` with NMEA parsing functions (ParseGGA, ParseRMC, coordinate conversion, checksum).
5. Create tests for all of the above.
6. Verify: `make build` and `make test` pass.

### Phase 2: GPS Publisher Component

1. Move and adapt `simulator.go` to `component/nmea/simulator.go`.
2. Create `component/nmea/config.go` with config parsing.
3. Create `component/nmea/gps.go` with:
   - `init()` registration as component `gps/nmea`
   - Constructor
   - `resource.Resource` interface
   - `sensor.GPS` interface (backed by parsed NMEA state)
   - `Readings()` method
   - `Start()` with serial/simulator reading loop
   - NATS publishing (raw `data` stream)
   - NCP resource surface: `state` request/reply, `event` fix-change publishing (REQ-NCP-1, REQ-NCP-3)
   - Mesh registration: ServiceDescriptor, ChannelDescriptors, and the `gorai.sensor.GPSReading` SchemaDescriptor (REQ-NCP-4, REQ-NCP-5); deregister on Close
   - VictoriaMetrics metrics push
4. Create tests.
5. Verify: `make test` passes.

### Phase 3: GPS Logger Service

1. Create `service/logger/config.go`.
2. Create `service/logger/logger.go` with:
   - `init()` registration as service `gps/logger`
   - Constructor
   - `resource.Resource` interface
   - NATS subscription and message handling
   - Verbose sentence type identification
3. Create tests.
4. Verify: `make test` passes.

### Phase 4: Documentation, Examples, Cleanup

1. Create `examples/robot.json`.
2. Update `README.md` for caddy-style usage.
3. Update `CLAUDE.md`.
4. Remove old `cmd/`, `deploy/`, `rdl/` directories.
5. Remove old `examples/native/` (replaced by caddy-style usage).
6. Verify: all tests pass, build succeeds.
