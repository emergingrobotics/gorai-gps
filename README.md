# Gorai GPS Service

A Gorai service that reads NMEA GPS data from a standard serial port and publishes it to NATS.

## Overview

This service provides GPS functionality as a **Go library** for integration into gorai's single-binary architecture. Import the packages directly into your robot's main binary.

## Quick Start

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

### Build

```bash
make build
```

This creates `bin/gps-native` - an example showing library usage.

### Run Example

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Run the example (uses built-in simulator)
make run
# or
./bin/gps-native
```

You'll see GPS data being published and logged in the same process.

## Using as a Library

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

## Integration with Gorai

### Adding GPS to your robot

```go
// In your gorai robot main.go
import "github.com/gorai/gorai-gps/pkg/gps/publisher"

func main() {
    // ... other gorai setup

    // Add GPS publisher
    gpsConfig := &publisher.Config{
        NATSURL:   natsURL,
        Device:    "/dev/ttyUSB0",  // or from config
        Namespace: "gorai",
        RobotName: robotName,
    }

    gpsPub, _ := publisher.New(gpsConfig)
    go gpsPub.Start(ctx)

    // ... rest of robot setup
}
```

### go.mod Integration

```go
module github.com/gorai/gorai

require (
    github.com/gorai/gorai-gps v0.1.0
    // ... other deps
)

// For local development
replace github.com/gorai/gorai-gps => ../gorai-gps
```

## Project Structure

```
gorai-gps/
├── pkg/gps/
│   ├── publisher/          # GPS publisher library
│   │   ├── publisher.go    # Main publisher API
│   │   └── simulator.go    # Built-in GPS simulator
│   └── logger/             # GPS logger library
│       └── logger.go       # Main logger API
├── examples/
│   └── native/             # Library usage example
│       └── main.go
├── cmd/                    # Future: Container binaries (see below)
│   ├── gps-publisher/
│   └── gps-logger/
├── Makefile                # Build automation
├── README.md               # This file
├── SIMULATOR.md            # Simulator documentation
└── go.mod                  # Single module
```

## Makefile Commands

```bash
make build      # Build native example
make run        # Run native example
make fmt        # Format code
make vet        # Run go vet
make test       # Run tests
make clean      # Clean artifacts
make deps       # Download dependencies
```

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

| Metric | Value |
|--------|-------|
| **Memory** | ~10-12 MB |
| **CPU** | <2% |
| **Startup** | <100ms |
| **Message rate** | 4-5 msg/sec (simulator) |

## Common Serial Devices

| Platform | Device Path | Notes |
|----------|-------------|-------|
| **Raspberry Pi (USB)** | `/dev/ttyUSB0` | USB GPS |
| **Raspberry Pi (GPIO)** | `/dev/ttyAMA0` | UART GPS |
| **Linux (USB)** | `/dev/ttyUSB0` | USB GPS |
| **Simulator** | `/dev/gps-sim` | Built-in (no hardware) |

## Testing

### With Simulator (Recommended)

```bash
make run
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

## Documentation

| File | Description |
|------|-------------|
| [README.md](README.md) | This file - quick start and usage |
| [SIMULATOR.md](SIMULATOR.md) | GPS simulator documentation |
| [TESTING.md](TESTING.md) | Testing without hardware |
| [CLAUDE.md](CLAUDE.md) | Architecture details |

---

## Future State: Container Deployment

> **Not Yet Implemented**: The following container-based deployment is planned for future phases when gorai adds container orchestration support. The code exists in `cmd/` but is not tested or recommended for use.

Container mode will provide standalone binaries for deployment via `podman compose` or K3s. This will be useful when:
- Deploying services as separate containers
- Using K3s/Kubernetes orchestration
- Needing service isolation

### Future Container Structure

```
cmd/                        # NOT YET IMPLEMENTED
├── gps-publisher/          # Standalone publisher binary
│   └── main.go
└── gps-logger/             # Standalone logger binary
    └── main.go
deploy/                     # NOT YET IMPLEMENTED
├── namespace.yaml          # K3s namespace
├── nats.yaml               # NATS deployment
├── gps-publisher.yaml      # Publisher deployment
└── gps-logger.yaml         # Logger deployment
```

See [CLAUDE.md](CLAUDE.md) for container architecture details (future reference).

---

## License

Apache 2.0 (same as Gorai)
