# Gorai GPS Service

A Gorai service that reads NMEA GPS data from a standard serial port and publishes it to NATS.

## Current Architecture (Single Binary)

The GPS service is designed as a **Go library** for integration into gorai's single-binary architecture.

```
┌─────────────────────────────────────────────┐
│              Gorai Robot Binary              │
│                                             │
│  ┌─────────────┐  ┌─────────────────────┐  │
│  │ GPS         │  │ Other Components    │  │
│  │ Publisher   │  │ (motors, sensors)   │  │
│  └──────┬──────┘  └──────────┬──────────┘  │
│         │                    │             │
│         └────────┬───────────┘             │
│                  ▼                         │
│            NATS Client                     │
└──────────────────┬──────────────────────────┘
                   │
                   ▼
            NATS Server (external)
```

## Message Flow

1. GPS Publisher (in robot binary) opens serial port (e.g., `/dev/ttyUSB0`)
2. Reads NMEA sentences line by line
3. Publishes each sentence to NATS topic `gorai.{robot}.gps.nmea`
4. Other components subscribe to parse and use GPS data

## Project Structure

```
gorai-gps/
├── CLAUDE.md                    # This file
├── README.md                    # User documentation
├── SIMULATOR.md                 # GPS simulator docs
├── Makefile                     # Build automation
├── go.mod                       # Single module
├── pkg/gps/
│   ├── publisher/               # GPS publisher library
│   │   ├── publisher.go         # Main publisher API
│   │   └── simulator.go         # Built-in GPS simulator
│   └── logger/                  # GPS logger library
│       └── logger.go            # Main logger API
├── examples/
│   └── native/                  # Library usage example
│       └── main.go
└── cmd/                         # Future: Container binaries
    ├── gps-publisher/
    └── gps-logger/
```

---

## Library API

### Publisher

```go
import "github.com/emergingrobotics/gorai-gps/pkg/gps/publisher"

config := &publisher.Config{
    NATSURL:   "nats://localhost:4222",
    Device:    "/dev/ttyUSB0",  // or "/dev/gps-sim" for simulator
    BaudRate:  9600,
    Namespace: "gorai",
    RobotName: "my-robot",
}

pub, err := publisher.New(config)
if err != nil {
    log.Fatal(err)
}

// Start in goroutine
go pub.Start(ctx)
```

### Logger

```go
import "github.com/emergingrobotics/gorai-gps/pkg/gps/logger"

config := &logger.Config{
    NATSURL:   "nats://localhost:4222",
    Namespace: "gorai",
    RobotName: "my-robot",
    Verbose:   true,
}

lgr, err := logger.New(config)
if err != nil {
    log.Fatal(err)
}

go lgr.Start(ctx)
```

### Custom Message Handler

```go
config := &logger.Config{
    // ...
    MessageHandler: func(msg logger.GPSMessage) {
        if strings.HasPrefix(msg.Sentence, "$GPRMC") {
            // Parse position, speed, course...
        }
    },
}
```

---

## GPS Simulator

The publisher includes a built-in simulator activated by using `/dev/gps-sim` as the device path:

```go
config := &publisher.Config{
    Device: "/dev/gps-sim",  // Activates simulator
    // ...
}
```

**Simulator generates:**
- **Start position:** Golden Gate Bridge (37.8199° N, 122.4783° W)
- **Movement:** 60 mph due east
- **Sentences:** GPGSV, GPRMC, GPGGA, GPGSA with proper checksums
- **Rate:** ~4-5 sentences/second

---

## NMEA Data Format

The GPS publisher reads standard NMEA 0183 sentences:

| Sentence | Description |
|----------|-------------|
| `$GPGGA` | Fix quality data (position, altitude, satellites) |
| `$GPRMC` | Recommended minimum (position, speed, course, date) |
| `$GPGSA` | Satellite status (DOP values, active satellites) |
| `$GPGSV` | Satellites in view |
| `$GPVTG` | Course over ground |

Published to NATS as JSON:

```json
{
  "sentence": "$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47",
  "timestamp": "2025-01-17T12:35:19Z",
  "source": "ttyUSB0"
}
```

---

## Integration with Gorai

### Adding GPS to your robot

```go
// In your gorai robot main.go
import "github.com/emergingrobotics/gorai-gps/pkg/gps/publisher"

func main() {
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    // ... other gorai setup

    // Add GPS publisher
    gpsConfig := &publisher.Config{
        NATSURL:   natsURL,
        Device:    "/dev/ttyUSB0",
        Namespace: "gorai",
        RobotName: robotName,
    }

    gpsPub, _ := publisher.New(gpsConfig)
    go gpsPub.Start(ctx)

    // ... rest of robot setup
}
```

### go.mod

```go
module github.com/emergingrobotics/gorai

require (
    github.com/emergingrobotics/gorai-gps v0.1.0
)

// For local development
replace github.com/emergingrobotics/gorai-gps => ../gorai-gps
```

---

## Example: Parse GPS Position

```go
sub, _ := nc.Subscribe("gorai.*.gps.nmea", func(m *nats.Msg) {
    var msg GPSMessage
    json.Unmarshal(m.Data, &msg)

    if strings.HasPrefix(msg.Sentence, "$GPGGA") {
        parts := strings.Split(msg.Sentence, ",")
        lat := parseCoordinate(parts[2], parts[3])
        lon := parseCoordinate(parts[4], parts[5])
        altitude := parts[9]

        log.Printf("Position: %.6f, %.6f, altitude: %sm", lat, lon, altitude)
    }
})
```

---

## Performance

| Metric | Value |
|--------|-------|
| Memory | ~10-12 MB |
| CPU | <2% |
| Startup | <100ms |
| Message rate | 4-5 msg/sec |

---

## Troubleshooting

### GPS device not found

```bash
ls -l /dev/ttyUSB*
sudo chmod 666 /dev/ttyUSB0
# Or: sudo usermod -a -G dialout $USER
```

### Use simulator for testing

```go
config.Device = "/dev/gps-sim"
```

---

# Future State: Container Deployment

> **Not Yet Implemented**: The following container/K3s deployment architecture is planned for future phases when gorai adds container orchestration support. This code exists but is not tested or recommended for current use.

## Future Container Architecture

```
gorai-gps namespace (K3s)
├── NATS (StatefulSet)
│   └── Message broker on port 4222
├── GPS Publisher (Deployment)
│   └── Reads NMEA from /dev/ttyUSB0, publishes to NATS
└── GPS Logger (Deployment)
    └── Subscribes and logs GPS data
```

## Future Files Structure

```
cmd/                             # NOT YET IMPLEMENTED
├── gps-publisher/
│   ├── main.go                  # Standalone publisher
│   └── Containerfile
└── gps-logger/
    ├── main.go                  # Standalone logger
    └── Containerfile
deploy/                          # NOT YET IMPLEMENTED
├── namespace.yaml
├── nats.yaml
├── gps-publisher.yaml
└── gps-logger.yaml
rdl/                             # NOT YET IMPLEMENTED
├── gps-component.json
└── robot-example.json
```

## Future Container Code Reference

The following code is preserved for future implementation.

### cmd/gps-publisher/main.go (Future)

```go
// ⚠️ FUTURE STATE - NOT YET IMPLEMENTED
package main

import (
    "bufio"
    "encoding/json"
    "log"
    "os"
    "os/signal"
    "strconv"
    "strings"
    "syscall"
    "time"

    "github.com/nats-io/nats.go"
    "go.bug.st/serial"
)

type GPSMessage struct {
    Sentence  string    `json:"sentence"`
    Timestamp time.Time `json:"timestamp"`
    Source    string    `json:"source"`
}

func main() {
    natsURL := getEnv("NATS_URL", "nats://nats:4222")
    serialDevice := getEnv("GPS_DEVICE", "/dev/ttyUSB0")
    baudRate := getEnvInt("GPS_BAUD_RATE", 9600)
    namespace := getEnv("GORAI_NAMESPACE", "gorai")
    robotName := getEnv("GORAI_ROBOT_NAME", "robot")

    log.Printf("Starting GPS Publisher...")
    log.Printf("  NATS URL: %s", natsURL)
    log.Printf("  Serial Device: %s", serialDevice)

    nc, err := connectNATS(natsURL, 30)
    if err != nil {
        log.Fatalf("Failed to connect to NATS: %v", err)
    }
    defer nc.Close()

    port, err := openSerialPort(serialDevice, baudRate, 10)
    if err != nil {
        log.Fatalf("Failed to open serial port: %v", err)
    }
    defer port.Close()

    sigChan := make(chan os.Signal, 1)
    signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

    go readGPS(port, nc, namespace, robotName, serialDevice)

    <-sigChan
    log.Println("Shutting down...")
}

// ... helper functions omitted for brevity
```

### cmd/gps-publisher/Containerfile (Future)

```dockerfile
# ⚠️ FUTURE STATE - NOT YET IMPLEMENTED
FROM golang:1.22-alpine AS builder
WORKDIR /build
COPY go.mod go.sum* ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 go build -o gps-publisher main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY --from=builder /build/gps-publisher .
RUN adduser -D -u 1000 app
USER app
CMD ["./gps-publisher"]
```

### deploy/gps-publisher.yaml (Future)

```yaml
# ⚠️ FUTURE STATE - NOT YET IMPLEMENTED
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gps-publisher
  namespace: gorai-gps
spec:
  replicas: 1
  selector:
    matchLabels:
      app: gps-publisher
  template:
    metadata:
      labels:
        app: gps-publisher
    spec:
      containers:
      - name: gps-publisher
        image: localhost/gps-publisher:latest
        imagePullPolicy: Never
        env:
        - name: NATS_URL
          value: "nats://nats:4222"
        - name: GPS_DEVICE
          value: "/dev/ttyUSB0"
        volumeMounts:
        - name: dev-ttyusb0
          mountPath: /dev/ttyUSB0
        securityContext:
          privileged: true
      volumes:
      - name: dev-ttyusb0
        hostPath:
          path: /dev/ttyUSB0
          type: CharDevice
```

### rdl/gps-component.json (Future)

```json
{
  "name": "main_gps",
  "type": "gps",
  "model": "nmea_serial",
  "attributes": {
    "serial_port": "/dev/ttyUSB0",
    "baud_rate": 9600
  },
  "external": {
    "enabled": true,
    "container": {
      "image": "localhost/gps-publisher:latest",
      "devices": ["/dev/ttyUSB0"]
    }
  }
}
```

---

## NATS Authentication

This service receives its NATS connection from the gorai robot runtime. It does not manage its own NATS credentials. It inherits the `robot-core` NKey permissions of the host robot. It must not create independent NATS connections. All NATS topics it publishes to must be within the robot's permission scope.

The GPS publisher reads from a local serial port -- there are no remote authentication concerns beyond NATS. The serial device is a physical connection, not a network resource.

For the gorai authentication architecture and NKey setup, see the [gorai core CLAUDE.md](../gorai/CLAUDE.md) Security & Authentication section.

## Future Enhancements

- [ ] NMEA sentence parsing library
- [ ] Parsed position data (lat/lon/alt) to separate topic
- [ ] GPS fix quality metrics to VictoriaMetrics
- [ ] Multiple GPS receiver support
- [ ] RTCM corrections for RTK GPS
- [ ] UBX protocol support for u-blox modules
- [ ] GPS time synchronization service
- [ ] GPS replay service for testing
- [ ] Geofencing service
- [ ] Waypoint navigation service

---

## License

Apache 2.0 (same as Gorai)
