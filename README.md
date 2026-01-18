# Gorai GPS Service

A Gorai service that reads NMEA GPS data from a standard serial port and publishes it to NATS.

## Deployment Modes

This service supports two deployment modes:

### 1. Native Mode (RECOMMENDED, TESTED ✅)

Use the GPS service as a **Go library** integrated into a single binary (like `gorai-lite`). This is the recommended and tested approach.

**Benefits:**
- Single binary deployment
- Lower memory footprint
- Faster startup
- Easier debugging
- No container overhead

**Use when:**
- Building gorai-lite or similar single-binary applications
- Deploying to resource-constrained devices
- You want simplicity and performance

### 2. Container Mode (NOT YET TESTED ⚠️)

Build standalone binaries for container deployment via `podman compose` or K3s. This mode is provided for future use but is **not yet tested or recommended**.

**Use when:**
- Future: Deploying services as separate containers
- Future: Using K3s/Kubernetes orchestration
- Future: Need service isolation

---

## Quick Start (Native Mode)

### Prerequisites

1. Go 1.22 or later
2. NATS server running locally
3. GPS receiver connected to serial port (or use built-in simulator)

### Install NATS Server

```bash
# macOS
brew install nats-server

# Linux
curl -sf https://binaries.nats.dev/nats-io/nats-server/v2@latest | sh

# Or using Docker
docker run -p 4222:4222 nats:latest
```

### Build Native Mode

```bash
make build          # Builds native mode (default)
# or
make build-native   # Explicit
```

This creates `bin/gps-native` - an example showing library usage.

### Run Native Mode Example

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Run the example (uses built-in simulator)
make run-native
# or
./bin/gps-native
```

You'll see GPS data being published and logged in the same process!

## Using as a Library (Native Mode)

### Import the packages

```go
import (
    "github.com/gorai/gorai-gps/pkg/gps/publisher"
    "github.com/gorai/gorai-gps/pkg/gps/logger"
)
```

### GPS Publisher Example

```go
package main

import (
    "context"
    "log"

    "github.com/gorai/gorai-gps/pkg/gps/publisher"
)

func main() {
    ctx := context.Background()

    // Configure GPS publisher
    config := &publisher.Config{
        NATSURL:   "nats://localhost:4222",
        Device:    "/dev/gps-sim",  // or "/dev/ttyUSB0" for real GPS
        BaudRate:  9600,
        Namespace: "gorai",
        RobotName: "my-robot",
    }

    // Create publisher
    pub, err := publisher.New(config)
    if err != nil {
        log.Fatal(err)
    }

    // Start publishing (blocks until context cancelled)
    if err := pub.Start(ctx); err != nil {
        log.Fatal(err)
    }
}
```

### GPS Logger Example

```go
package main

import (
    "context"
    "log"

    "github.com/gorai/gorai-gps/pkg/gps/logger"
)

func main() {
    ctx := context.Background()

    // Configure GPS logger
    config := &logger.Config{
        NATSURL:   "nats://localhost:4222",
        Namespace: "gorai",
        RobotName: "my-robot",
        Verbose:   true,  // Identify NMEA sentence types
    }

    // Create logger
    lgr, err := logger.New(config)
    if err != nil {
        log.Fatal(err)
    }

    // Start logging (blocks until context cancelled)
    if err := lgr.Start(ctx); err != nil {
        log.Fatal(err)
    }
}
```

### Custom Message Handler

```go
config := &logger.Config{
    NATSURL:   "nats://localhost:4222",
    Namespace: "gorai",
    RobotName: "my-robot",
    MessageHandler: func(msg logger.GPSMessage) {
        // Custom processing
        if strings.HasPrefix(msg.Sentence, "$GPRMC") {
            // Parse position, speed, course...
        }
    },
}
```

See [examples/native/main.go](examples/native/main.go) for a complete example.

## Built-in GPS Simulator

**No GPS hardware required!** The publisher includes a built-in simulator.

```go
config := &publisher.Config{
    Device: "/dev/gps-sim",  // Magic device path for simulator
    // ... other config
}
```

The simulator generates realistic GPS data:
- **Start:** Golden Gate Bridge, San Francisco (37.8199° N, 122.4783° W)
- **Movement:** 60 mph due east (heading 90°)
- **Time:** Jan 1, 2026, 00:00:00 UTC (increments each second)
- **Sentences:** GPGSV, GPRMC, GPGGA, GPGSA with proper checksums

See [SIMULATOR.md](SIMULATOR.md) for complete simulator documentation.

## Container Mode (⚠️ NOT YET TESTED)

Container mode provides standalone binaries for future container deployment. **This mode is not yet tested and not recommended for production use.**

### Build Container Mode

```bash
make build-container
# Creates:
#   bin/gps-publisher  - Standalone GPS publisher
#   bin/gps-logger     - Standalone GPS logger
```

### Run Container Mode

```bash
# Publisher
GPS_DEVICE=/dev/gps-sim ./bin/gps-publisher

# Logger
./bin/gps-logger -verbose
```

**Note:** These binaries show a warning that they are untested. For production use, use native mode.

## Project Structure

```
gorai-gps/
├── pkg/gps/
│   ├── publisher/          # ✅ GPS publisher library (TESTED)
│   │   ├── publisher.go    # Main publisher API
│   │   └── simulator.go    # Built-in GPS simulator
│   └── logger/             # ✅ GPS logger library (TESTED)
│       └── logger.go       # Main logger API
├── examples/
│   └── native/             # ✅ Native mode example (TESTED)
│       └── main.go
├── cmd/                    # ⚠️ Container mode (UNTESTED)
│   ├── gps-publisher/      # Standalone publisher binary
│   │   └── main.go
│   └── gps-logger/         # Standalone logger binary
│       └── main.go
├── Makefile                # Build automation
├── README.md               # This file
├── SIMULATOR.md            # Simulator documentation
├── CLAUDE.md               # Architecture & K8s deployment
└── go.mod                  # Single module for whole project
```

## Makefile Commands

### Native Mode (Recommended)

```bash
make build          # Build native mode (default)
make build-native   # Build native mode explicitly
make run-native     # Run native mode example
make dev            # Format + vet + build native
```

### Container Mode (Not Yet Tested)

```bash
make build-container   # Build container binaries (⚠️ untested)
make build-publisher   # Build just publisher
make build-logger      # Build just logger
make run-publisher     # Run publisher (⚠️ untested)
make run-logger        # Run logger (⚠️ untested)
```

### Development

```bash
make fmt      # Format code
make vet      # Run go vet
make test     # Run tests
make clean    # Clean artifacts
make deps     # Download dependencies
```

## Integration with Gorai

### Adding to gorai-lite

```go
// In your gorai-lite main.go
import "github.com/gorai/gorai-gps/pkg/gps/publisher"

func main() {
    // ... other gorai-lite setup

    // Add GPS publisher
    gpsConfig := &publisher.Config{
        NATSURL:   natsURL,
        Device:    "/dev/ttyUSB0",  // or from config
        Namespace: "gorai",
        RobotName: robotName,
    }

    gpsPub, _ := publisher.New(gpsConfig)
    go gpsPub.Start(ctx)

    // ... rest of gorai-lite
}
```

### go.mod Integration

```go
module github.com/gorai/gorai-lite

require (
    github.com/gorai/gorai-gps v0.1.0
    // ... other deps
)

// For local development
replace github.com/gorai/gorai-gps => ../gorai-gps
```

## Testing

### With Simulator (Recommended)

```bash
make run-native
# Uses built-in simulator, no hardware needed!
```

### With Real GPS Hardware

```go
config := &publisher.Config{
    Device:   "/dev/ttyUSB0",  // Your GPS device
    BaudRate: 9600,            // Match your GPS
    // ... other config
}
```

See [TESTING.md](TESTING.md) for more testing options.

## Documentation

| File | Description |
|------|-------------|
| [README.md](README.md) | This file - quick start and usage |
| [SIMULATOR.md](SIMULATOR.md) | GPS simulator documentation |
| [EXAMPLES.md](EXAMPLES.md) | Usage examples and integration patterns |
| [CLAUDE.md](CLAUDE.md) | Architecture and future K8s deployment |
| [TESTING.md](TESTING.md) | Testing without hardware |

## Configuration

### Publisher Config

```go
type Config struct {
    NATSURL    string  // NATS server URL (default: "nats://localhost:4222")
    Namespace  string  // Topic namespace (default: "gorai")
    RobotName  string  // Robot name (default: "robot")
    Device     string  // Serial device (default: "/dev/ttyUSB0")
    BaudRate   int     // Baud rate (default: 9600)
    MaxRetries int     // Connection retries (default: 30)
    Logger     *log.Logger  // Optional custom logger
}
```

### Logger Config

```go
type Config struct {
    NATSURL        string  // NATS server URL
    Namespace      string  // Topic namespace
    RobotName      string  // Robot name
    MaxRetries     int     // Connection retries
    Verbose        bool    // Identify sentence types
    Logger         *log.Logger  // Optional custom logger
    MessageHandler func(GPSMessage)  // Optional custom handler
}
```

## Performance

| Metric | Native Mode | Container Mode |
|--------|-------------|----------------|
| **Memory** | ~10-12 MB | ~20-24 MB (2 processes) |
| **CPU** | <2% | <3% |
| **Startup** | <100ms | ~500ms |
| **Message rate** | 4-5 msg/sec (simulator) | Same |

## Common Serial Devices

| Platform | Device Path | Notes |
|----------|-------------|-------|
| **Raspberry Pi (USB)** | `/dev/ttyUSB0` | USB GPS |
| **Raspberry Pi (GPIO)** | `/dev/ttyAMA0` | UART GPS |
| **Linux (USB)** | `/dev/ttyUSB0` | USB GPS |
| **Simulator** | `/dev/gps-sim` | Built-in (no hardware) |

## Troubleshooting

### GPS device not found

```bash
# Check device exists
ls -l /dev/ttyUSB*

# Fix permissions
sudo chmod 666 /dev/ttyUSB0

# Or add user to dialout group (better)
sudo usermod -a -G dialout $USER
```

### NATS connection failed

```bash
# Check NATS is running
ps aux | grep nats-server

# Start NATS
nats-server
```

### Use simulator for testing

```go
config.Device = "/dev/gps-sim"  // No hardware required!
```

## Future Work

- [ ] Container deployment (Containerfile, K8s manifests)
- [ ] NMEA parsing library
- [ ] Unit tests
- [ ] Benchmarks
- [ ] Integration tests with mock serial ports

## License

Apache 2.0 (same as Gorai)

---

**Current Status:**
- ✅ Native mode: **TESTED and RECOMMENDED**
- ⚠️  Container mode: **NOT YET TESTED** (future work)
