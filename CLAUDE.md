# Gorai GPS Service

A Gorai service that reads NMEA GPS data from a standard serial port and publishes it to NATS.

## Architecture

```
gorai-gps namespace
├── NATS (StatefulSet)
│   └── Message broker on port 4222
├── GPS Publisher (Deployment)
│   └── Reads NMEA sentences from /dev/ttyUSB0 and publishes to "gps.nmea"
└── GPS Logger (Deployment)
    └── Subscribes to "gps.nmea" and prints GPS data to logs
```

## Message Flow

1. GPS Publisher opens serial port (e.g., `/dev/ttyUSB0`)
2. Reads NMEA sentences line by line
3. Publishes each sentence to NATS topic `gorai.{namespace}.gps.nmea`
4. GPS Logger subscribes and prints to logs
5. Other services can subscribe to parse and use GPS data

## Files Structure

```
gorai-gps/
├── CLAUDE.md                    # This file
├── README.md                    # User documentation
├── Makefile                     # Build automation
├── gps-publisher/               # GPS serial reader and publisher
│   ├── main.go
│   ├── go.mod
│   ├── go.sum
│   └── Containerfile
├── gps-logger/                  # Example consumer (logs GPS strings)
│   ├── main.go
│   ├── go.mod
│   ├── go.sum
│   └── Containerfile
├── deploy/                      # K3s deployment manifests
│   ├── namespace.yaml
│   ├── nats.yaml
│   ├── gps-publisher.yaml
│   └── gps-logger.yaml
└── rdl/                         # RDL fragments
    ├── gps-component.json       # GPS component definition
    └── robot-example.json       # Full robot example with GPS
```

---

## GPS Publisher Service

### gps-publisher/main.go

```go
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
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

// GPSMessage represents a single NMEA sentence with metadata
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"` // e.g., "ttyUSB0"
}

func main() {
	// Get configuration from environment
	natsURL := getEnv("NATS_URL", "nats://nats:4222")
	serialDevice := getEnv("GPS_DEVICE", "/dev/ttyUSB0")
	baudRate := getEnvInt("GPS_BAUD_RATE", 9600)
	namespace := getEnv("GORAI_NAMESPACE", "gorai")
	robotName := getEnv("GORAI_ROBOT_NAME", "robot")

	log.Printf("Starting GPS Publisher...")
	log.Printf("  NATS URL: %s", natsURL)
	log.Printf("  Serial Device: %s", serialDevice)
	log.Printf("  Baud Rate: %d", baudRate)
	log.Printf("  Namespace: %s", namespace)

	// Connect to NATS with retry logic
	nc, err := connectNATS(natsURL, 30)
	if err != nil {
		log.Fatalf("Failed to connect to NATS: %v", err)
	}
	defer nc.Close()

	log.Println("Connected to NATS successfully")

	// Open serial port with retry logic
	port, err := openSerialPort(serialDevice, baudRate, 10)
	if err != nil {
		log.Fatalf("Failed to open serial port: %v", err)
	}
	defer port.Close()

	log.Printf("Opened serial port %s successfully", serialDevice)

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start reading GPS data
	go readGPS(port, nc, namespace, robotName, serialDevice)

	log.Println("GPS Publisher running (Ctrl+C to stop)...")

	// Wait for interrupt
	<-sigChan
	log.Println("Shutting down...")
}

func connectNATS(url string, maxRetries int) (*nats.Conn, error) {
	var nc *nats.Conn
	var err error

	for i := 0; i < maxRetries; i++ {
		nc, err = nats.Connect(url, nats.MaxReconnects(-1))
		if err == nil {
			return nc, nil
		}
		log.Printf("NATS connection attempt %d/%d failed: %v (retrying...)", i+1, maxRetries, err)
		time.Sleep(2 * time.Second)
	}

	return nil, err
}

func openSerialPort(device string, baudRate, maxRetries int) (serial.Port, error) {
	mode := &serial.Mode{
		BaudRate: baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	var port serial.Port
	var err error

	for i := 0; i < maxRetries; i++ {
		port, err = serial.Open(device, mode)
		if err == nil {
			return port, nil
		}
		log.Printf("Serial port open attempt %d/%d failed: %v (retrying...)", i+1, maxRetries, err)
		time.Sleep(2 * time.Second)
	}

	return nil, err
}

func readGPS(port serial.Port, nc *nats.Conn, namespace, robotName, deviceName string) {
	scanner := bufio.NewScanner(port)
	topic := namespace + "." + robotName + ".gps.nmea"
	lineCount := 0
	errorCount := 0

	log.Printf("Publishing GPS data to topic: %s", topic)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines
		if line == "" {
			continue
		}

		// Basic NMEA validation - must start with $ or !
		if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "!") {
			log.Printf("Skipping non-NMEA line: %s", line)
			continue
		}

		lineCount++

		// Create message
		msg := GPSMessage{
			Sentence:  line,
			Timestamp: time.Now().UTC(),
			Source:    deviceName,
		}

		// Marshal to JSON
		data, err := json.Marshal(msg)
		if err != nil {
			log.Printf("Error marshaling message: %v", err)
			errorCount++
			continue
		}

		// Publish to NATS
		if err := nc.Publish(topic, data); err != nil {
			log.Printf("Error publishing message: %v", err)
			errorCount++
			continue
		}

		// Log progress every 100 sentences
		if lineCount%100 == 0 {
			log.Printf("Published %d GPS sentences (errors: %d)", lineCount, errorCount)
		}
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Error reading from serial port: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if result, err := strconv.Atoi(value); err == nil {
			return result
		}
	}
	return defaultValue
}
```

### gps-publisher/go.mod

```go
module github.com/gorai/gorai-gps/gps-publisher

go 1.22

require (
	github.com/nats-io/nats.go v1.37.0
	go.bug.st/serial v1.6.2
)

require (
	github.com/creack/goselect v0.1.2 // indirect
	github.com/klauspost/compress v1.17.2 // indirect
	github.com/nats-io/nkeys v0.4.7 // indirect
	github.com/nats-io/nuid v1.0.1 // indirect
	golang.org/x/crypto v0.18.0 // indirect
	golang.org/x/sys v0.16.0 // indirect
)

replace github.com/gorai/gorai => ../../gorai
```

### gps-publisher/Containerfile

```dockerfile
# Build stage
FROM golang:1.22-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum* ./
RUN go mod download

# Copy source
COPY main.go ./

# Build for target architecture
RUN CGO_ENABLED=0 go build -o gps-publisher main.go

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/gps-publisher .

# Run as non-root user
RUN adduser -D -u 1000 app
USER app

CMD ["./gps-publisher"]
```

---

## GPS Logger Service (Example Consumer)

### gps-logger/main.go

```go
package main

import (
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
)

// GPSMessage represents a single NMEA sentence with metadata
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

func main() {
	// Get configuration from environment
	natsURL := getEnv("NATS_URL", "nats://nats:4222")
	namespace := getEnv("GORAI_NAMESPACE", "gorai")
	robotName := getEnv("GORAI_ROBOT_NAME", "robot")

	log.Printf("Starting GPS Logger...")
	log.Printf("  NATS URL: %s", natsURL)
	log.Printf("  Namespace: %s", namespace)

	// Connect to NATS with retry logic
	nc, err := connectNATS(natsURL, 30)
	if err != nil {
		log.Fatalf("Failed to connect to NATS: %v", err)
	}
	defer nc.Close()

	log.Println("Connected to NATS successfully")

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Subscribe to GPS topic
	topic := namespace + "." + robotName + ".gps.nmea"
	log.Printf("Subscribing to topic: %s", topic)

	messageCount := 0

	sub, err := nc.Subscribe(topic, func(m *nats.Msg) {
		var msg GPSMessage
		if err := json.Unmarshal(m.Data, &msg); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			return
		}

		messageCount++

		// Log GPS sentence with timestamp
		log.Printf("[%s] %s (from %s)",
			msg.Timestamp.Format(time.RFC3339),
			msg.Sentence,
			msg.Source)

		// Parse and log specific sentence types for debugging
		if len(msg.Sentence) >= 6 {
			sentenceType := msg.Sentence[3:6]
			switch sentenceType {
			case "GGA":
				log.Printf("  → Fix Quality Data")
			case "RMC":
				log.Printf("  → Recommended Minimum Data")
			case "GSA":
				log.Printf("  → Satellite Status")
			case "GSV":
				log.Printf("  → Satellites in View")
			case "VTG":
				log.Printf("  → Course Over Ground")
			}
		}
	})

	if err != nil {
		log.Fatalf("Error subscribing: %v", err)
	}
	defer sub.Unsubscribe()

	log.Println("GPS Logger running (Ctrl+C to stop)...")

	// Wait for interrupt
	<-sigChan
	log.Printf("Shutting down... (processed %d messages)", messageCount)
}

func connectNATS(url string, maxRetries int) (*nats.Conn, error) {
	var nc *nats.Conn
	var err error

	for i := 0; i < maxRetries; i++ {
		nc, err = nats.Connect(url, nats.MaxReconnects(-1))
		if err == nil {
			return nc, nil
		}
		log.Printf("NATS connection attempt %d/%d failed: %v (retrying...)", i+1, maxRetries, err)
		time.Sleep(2 * time.Second)
	}

	return nil, err
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
```

### gps-logger/go.mod

```go
module github.com/gorai/gorai-gps/gps-logger

go 1.22

require github.com/nats-io/nats.go v1.37.0

require (
	github.com/klauspost/compress v1.17.2 // indirect
	github.com/nats-io/nkeys v0.4.7 // indirect
	github.com/nats-io/nuid v1.0.1 // indirect
	golang.org/x/crypto v0.18.0 // indirect
	golang.org/x/sys v0.16.0 // indirect
)

replace github.com/gorai/gorai => ../../gorai
```

### gps-logger/Containerfile

```dockerfile
# Build stage
FROM golang:1.22-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum* ./
RUN go mod download

# Copy source
COPY main.go ./

# Build for target architecture
RUN CGO_ENABLED=0 go build -o gps-logger main.go

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/gps-logger .

# Run as non-root user
RUN adduser -D -u 1000 app
USER app

CMD ["./gps-logger"]
```

---

## K3s Deployment Manifests

### deploy/namespace.yaml

```yaml
---
apiVersion: v1
kind: Namespace
metadata:
  name: gorai-gps
  labels:
    app: gorai-gps
```

### deploy/nats.yaml

```yaml
---
apiVersion: v1
kind: Service
metadata:
  name: nats
  namespace: gorai-gps
  labels:
    app: nats
spec:
  selector:
    app: nats
  ports:
  - name: client
    port: 4222
    targetPort: 4222
  clusterIP: None  # Headless service
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: nats
  namespace: gorai-gps
  labels:
    app: nats
spec:
  serviceName: nats
  replicas: 1
  selector:
    matchLabels:
      app: nats
  template:
    metadata:
      labels:
        app: nats
    spec:
      containers:
      - name: nats
        image: nats:2.10-alpine
        ports:
        - containerPort: 4222
          name: client
        - containerPort: 8222
          name: monitor
        args:
        - --http_port=8222
        resources:
          requests:
            memory: "64Mi"
            cpu: "100m"
          limits:
            memory: "128Mi"
            cpu: "200m"
        livenessProbe:
          httpGet:
            path: /healthz
            port: 8222
          initialDelaySeconds: 10
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /healthz
            port: 8222
          initialDelaySeconds: 5
          periodSeconds: 5
```

### deploy/gps-publisher.yaml

```yaml
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gps-publisher
  namespace: gorai-gps
  labels:
    app: gps-publisher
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
        - name: GPS_BAUD_RATE
          value: "9600"
        - name: GORAI_NAMESPACE
          value: "gorai"
        - name: GORAI_ROBOT_NAME
          value: "gps-robot"
        resources:
          requests:
            memory: "32Mi"
            cpu: "50m"
          limits:
            memory: "64Mi"
            cpu: "100m"
        # Mount serial device
        volumeMounts:
        - name: dev-ttyusb0
          mountPath: /dev/ttyUSB0
        securityContext:
          privileged: true  # Required for serial port access
      volumes:
      - name: dev-ttyusb0
        hostPath:
          path: /dev/ttyUSB0
          type: CharDevice
      restartPolicy: Always
```

### deploy/gps-logger.yaml

```yaml
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gps-logger
  namespace: gorai-gps
  labels:
    app: gps-logger
spec:
  replicas: 1
  selector:
    matchLabels:
      app: gps-logger
  template:
    metadata:
      labels:
        app: gps-logger
    spec:
      containers:
      - name: gps-logger
        image: localhost/gps-logger:latest
        imagePullPolicy: Never
        env:
        - name: NATS_URL
          value: "nats://nats:4222"
        - name: GORAI_NAMESPACE
          value: "gorai"
        - name: GORAI_ROBOT_NAME
          value: "gps-robot"
        resources:
          requests:
            memory: "32Mi"
            cpu: "50m"
          limits:
            memory: "64Mi"
            cpu: "100m"
      restartPolicy: Always
```

---

## RDL Fragments

### rdl/gps-component.json

This is a GPS component definition that can be included in a robot configuration.

```json
{
  "name": "main_gps",
  "type": "gps",
  "model": "nmea_serial",
  "log_level": "info",
  "attributes": {
    "serial_port": "/dev/ttyUSB0",
    "baud_rate": 9600,
    "sample_rate": 1
  },
  "external": {
    "enabled": true,
    "container": {
      "image": "localhost/gps-publisher:latest",
      "devices": ["/dev/ttyUSB0"],
      "environment": {
        "GPS_DEVICE": "/dev/ttyUSB0",
        "GPS_BAUD_RATE": "9600"
      }
    },
    "managed": true,
    "restart": "always"
  }
}
```

### rdl/robot-example.json

A complete robot configuration with GPS component.

```json
{
  "$schema": "https://gorai.dev/schemas/rdl-v3.json",
  "version": "3",
  "robot": {
    "name": "gps-robot",
    "namespace": "gorai",
    "description": "Example robot with GPS sensor"
  },
  "platform": {
    "minimum": "pi4-4gb",
    "recommended": "pi5-8gb",
    "storage": "ssd-required"
  },
  "nats": {
    "url": "${NATS_URL:-nats://localhost:4222}",
    "jetstream": true
  },
  "prometheus": {
    "url": "http://localhost:9090",
    "metrics_port": 9091,
    "scrape_interval": "5s",
    "retention": "15d"
  },
  "components": [
    {
      "name": "main_gps",
      "type": "gps",
      "model": "nmea_serial",
      "log_level": "info",
      "attributes": {
        "serial_port": "/dev/ttyUSB0",
        "baud_rate": 9600,
        "sample_rate": 1
      }
    }
  ],
  "services": [
    {
      "name": "gps_publisher",
      "type": "sensor_bridge",
      "model": "nmea_gps",
      "log_level": "info",
      "external": {
        "enabled": true,
        "container": {
          "image": "localhost/gps-publisher:latest",
          "devices": ["/dev/ttyUSB0"],
          "environment": {
            "GPS_DEVICE": "/dev/ttyUSB0",
            "GPS_BAUD_RATE": "9600",
            "GORAI_NAMESPACE": "gorai",
            "GORAI_ROBOT_NAME": "gps-robot"
          }
        },
        "managed": true,
        "restart": "always"
      },
      "attributes": {
        "output_topic": "gorai.gps-robot.gps.nmea"
      }
    },
    {
      "name": "gps_logger",
      "type": "data_logger",
      "model": "nmea_logger",
      "log_level": "info",
      "external": {
        "enabled": true,
        "container": {
          "image": "localhost/gps-logger:latest",
          "environment": {
            "GORAI_NAMESPACE": "gorai",
            "GORAI_ROBOT_NAME": "gps-robot"
          }
        },
        "managed": true,
        "restart": "always"
      },
      "depends_on": ["gps_publisher"]
    }
  ],
  "log": {
    "level": "info",
    "format": "json",
    "output": "stdout"
  },
  "dashboard": {
    "enabled": true,
    "listen": ":8080"
  }
}
```

---

## Makefile

```makefile
.PHONY: help build build-native build-arm64 deploy undeploy logs clean test

# Default target
help:
	@echo "Gorai GPS Service - Build & Deploy"
	@echo ""
	@echo "Usage:"
	@echo "  make build          - Build containers for local arch"
	@echo "  make build-native   - Build native binaries"
	@echo "  make build-arm64    - Build ARM64 containers"
	@echo "  make deploy         - Deploy to K3s"
	@echo "  make undeploy       - Remove from K3s"
	@echo "  make logs           - Stream logs from gps-logger"
	@echo "  make clean          - Clean built artifacts"
	@echo "  make test           - Run tests"

# Build containers for local architecture
build:
	@echo "Building GPS Publisher..."
	podman build -t localhost/gps-publisher:latest ./gps-publisher
	@echo "Building GPS Logger..."
	podman build -t localhost/gps-logger:latest ./gps-logger

# Build native binaries for local testing
build-native:
	@echo "Building native binaries..."
	mkdir -p bin
	cd gps-publisher && go build -o ../bin/gps-publisher main.go
	cd gps-logger && go build -o ../bin/gps-logger main.go
	@echo "Binaries built in ./bin/"

# Build for ARM64 (Raspberry Pi)
build-arm64:
	@echo "Building GPS Publisher (ARM64)..."
	podman build --platform linux/arm64 -t localhost/gps-publisher:latest ./gps-publisher
	@echo "Building GPS Logger (ARM64)..."
	podman build --platform linux/arm64 -t localhost/gps-logger:latest ./gps-logger

# Deploy to K3s
deploy:
	@echo "Deploying to K3s..."
	kubectl apply -f deploy/namespace.yaml
	kubectl apply -f deploy/nats.yaml
	kubectl apply -f deploy/gps-publisher.yaml
	kubectl apply -f deploy/gps-logger.yaml
	@echo "Waiting for pods to be ready..."
	kubectl wait --for=condition=ready pod -l app=nats -n gorai-gps --timeout=60s
	kubectl wait --for=condition=ready pod -l app=gps-publisher -n gorai-gps --timeout=60s
	kubectl wait --for=condition=ready pod -l app=gps-logger -n gorai-gps --timeout=60s
	@echo "Deployment complete!"

# Remove from K3s
undeploy:
	@echo "Removing from K3s..."
	kubectl delete namespace gorai-gps

# Stream logs from GPS logger
logs:
	kubectl logs -n gorai-gps -l app=gps-logger -f

# Stream logs from GPS publisher
logs-publisher:
	kubectl logs -n gorai-gps -l app=gps-publisher -f

# Clean built artifacts
clean:
	rm -rf bin/
	rm -f gps-publisher/gps-publisher
	rm -f gps-logger/gps-logger

# Run tests
test:
	cd gps-publisher && go test -v ./...
	cd gps-logger && go test -v ./...

# Initialize modules
init:
	@echo "Initializing Go modules..."
	cd gps-publisher && go mod download
	cd gps-logger && go mod download
```

---

## Usage

### Prerequisites

1. K3s installed on your system
2. GPS receiver connected to serial port (e.g., `/dev/ttyUSB0`)
3. `podman` or `docker` for building containers
4. `kubectl` configured for your K3s cluster

### Quick Start

#### 1. Build the containers

```bash
make build
```

For Raspberry Pi (from x86 dev machine):
```bash
make build-arm64
```

#### 2. Deploy to K3s

```bash
make deploy
```

#### 3. Watch the logs

```bash
make logs
```

You should see GPS NMEA sentences being logged:

```
2025-01-17T12:00:00Z [2025-01-17T12:00:00Z] $GPGGA,120000.00,3723.46587704,N,12202.26957864,W,2,6,1.2,18.893,M,-25.669,M,2.0,0031*4F (from ttyUSB0)
2025-01-17T12:00:00Z   → Fix Quality Data
2025-01-17T12:00:01Z [2025-01-17T12:00:01Z] $GPRMC,120001.00,A,3723.46587704,N,12202.26957864,W,0.0,0.0,170125,0.0,E,D*2B (from ttyUSB0)
2025-01-17T12:00:01Z   → Recommended Minimum Data
```

#### 4. Cleanup

```bash
make undeploy
```

### Local Testing (Native)

For development without K3s:

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Build and run publisher
make build-native
NATS_URL=nats://localhost:4222 GPS_DEVICE=/dev/ttyUSB0 ./bin/gps-publisher

# Terminal 3: Run logger
NATS_URL=nats://localhost:4222 ./bin/gps-logger
```

### Custom Configuration

Edit environment variables in `deploy/gps-publisher.yaml`:

```yaml
env:
- name: GPS_DEVICE
  value: "/dev/ttyAMA0"  # Change to your serial port
- name: GPS_BAUD_RATE
  value: "4800"          # Change baud rate
- name: GORAI_NAMESPACE
  value: "myboat"        # Change namespace
```

---

## NMEA GPS Data Format

The GPS publisher reads standard NMEA 0183 sentences. Common sentence types:

| Sentence | Description | Example |
|----------|-------------|---------|
| `$GPGGA` | Fix quality data | `$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47` |
| `$GPRMC` | Recommended minimum data | `$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A` |
| `$GPGSA` | Satellite status | `$GPGSA,A,3,04,05,,09,12,,,24,,,,,2.5,1.3,2.1*39` |
| `$GPGSV` | Satellites in view | `$GPGSV,2,1,08,01,40,083,46,02,17,308,41,12,07,344,39,14,22,228,45*75` |
| `$GPVTG` | Course over ground | `$GPVTG,054.7,T,034.4,M,005.5,N,010.2,K*48` |

All sentences are published as-is to NATS in JSON format:

```json
{
  "sentence": "$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47",
  "timestamp": "2025-01-17T12:35:19Z",
  "source": "ttyUSB0"
}
```

---

## Integration Examples

### Example 1: Parse GPS Position

Create a new service that subscribes to `gorai.*.gps.nmea` and parses position:

```go
sub, _ := nc.Subscribe("gorai.*.gps.nmea", func(m *nats.Msg) {
    var msg GPSMessage
    json.Unmarshal(m.Data, &msg)

    if strings.HasPrefix(msg.Sentence, "$GPGGA") {
        // Parse GGA sentence for position
        parts := strings.Split(msg.Sentence, ",")
        lat := parseCoordinate(parts[2], parts[3])
        lon := parseCoordinate(parts[4], parts[5])
        altitude := parts[9]

        log.Printf("Position: %.6f, %.6f, altitude: %sm", lat, lon, altitude)
    }
})
```

### Example 2: Store GPS Track

Use JetStream to persist GPS data:

```go
js, _ := nc.JetStream()

// Create stream for GPS data
js.AddStream(&nats.StreamConfig{
    Name:     "GPS_TRACK",
    Subjects: []string{"gorai.*.gps.nmea"},
    MaxAge:   24 * time.Hour,
})

// All GPS data is now stored for 24 hours
```

### Example 3: Geofencing

Create an alert service that monitors GPS position:

```go
sub, _ := nc.Subscribe("gorai.*.gps.position", func(m *nats.Msg) {
    var pos Position
    json.Unmarshal(m.Data, &pos)

    if !isWithinBoundary(pos.Lat, pos.Lon) {
        nc.Publish("gorai.alerts.geofence", []byte("Robot outside boundary!"))
    }
})
```

---

## Troubleshooting

### GPS device not found

```bash
# Check if device exists
ls -l /dev/ttyUSB*

# Check permissions
sudo chmod 666 /dev/ttyUSB0

# Or add user to dialout group
sudo usermod -a -G dialout $USER
```

### No GPS data

```bash
# Test serial port manually
screen /dev/ttyUSB0 9600

# Or use cat
cat /dev/ttyUSB0

# You should see NMEA sentences scrolling
```

### Publisher pod not starting

```bash
# Check pod status
kubectl get pods -n gorai-gps

# View pod logs
kubectl logs -n gorai-gps gps-publisher-xxxxx

# Describe pod for events
kubectl describe pod -n gorai-gps gps-publisher-xxxxx
```

### Adjust serial port in K3s

If your GPS is on a different serial port, update the deployment:

```bash
# Edit deployment
kubectl edit deployment gps-publisher -n gorai-gps

# Change:
#   - name: GPS_DEVICE
#     value: "/dev/ttyAMA0"  # or /dev/ttyS0, etc.
#
# And update volumes:
#   - name: dev-tty
#     hostPath:
#       path: /dev/ttyAMA0
#       type: CharDevice
```

---

## Future Enhancements

- [ ] Add NMEA sentence parsing library
- [ ] Publish parsed position data (lat/lon/alt) to separate topic
- [ ] Add GPS fix quality metrics to Prometheus
- [ ] Support multiple GPS receivers
- [ ] Add RTCM corrections for RTK GPS
- [ ] Add UBX protocol support for u-blox GPS modules
- [ ] Add GPS time synchronization service
- [ ] Create GPS replay service for testing (playback from log files)
- [ ] Add geofencing service
- [ ] Add waypoint navigation service

---

## License

Apache 2.0 (same as Gorai)
