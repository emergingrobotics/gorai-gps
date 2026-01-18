# Gorai GPS Service

A Gorai service that reads NMEA GPS data from a standard serial port and publishes it to NATS.

## Quick Start (Command Line Testing)

### Prerequisites

1. Go 1.22 or later
2. NATS server running locally
3. GPS receiver connected to serial port (or GPS simulator)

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
cd gorai-gps
make build
```

This creates two binaries in `bin/`:
- `bin/gps-publisher` - Reads from serial port and publishes to NATS
- `bin/gps-logger` - Subscribes to NATS and logs GPS sentences

### Test Without GPS Hardware

If you don't have GPS hardware, you can simulate GPS data:

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Simulate GPS data on a virtual serial port
# Using socat (install: brew install socat / apt-get install socat)
socat -d -d pty,raw,echo=0 pty,raw,echo=0
# This will output two device paths, e.g., /dev/ttys002 and /dev/ttys003

# Terminal 3: Send fake NMEA data to one end
cat > /dev/ttys002 << 'EOF'
$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47
$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A
$GPGSA,A,3,04,05,,09,12,,,24,,,,,2.5,1.3,2.1*39
EOF

# Terminal 4: Run publisher pointing to the other end
GPS_DEVICE=/dev/ttys003 ./bin/gps-publisher

# Terminal 5: Run logger
./bin/gps-logger
```

### Test With Real GPS Hardware

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Check your GPS device
ls -l /dev/tty*
# Look for /dev/ttyUSB0, /dev/ttyAMA0, or similar

# Verify GPS is outputting data
cat /dev/ttyUSB0
# You should see NMEA sentences scrolling

# Run publisher (default device is /dev/ttyUSB0)
./bin/gps-publisher

# Or specify a different device and baud rate
./bin/gps-publisher -device /dev/ttyAMA0 -baud-rate 4800

# Terminal 3: Run logger
./bin/gps-logger

# Or with verbose output
./bin/gps-logger -verbose
```

## Command Line Options

### GPS Publisher

```bash
./bin/gps-publisher -help

Options:
  -nats-url string
        NATS server URL (default "nats://localhost:4222")
  -device string
        Serial device path (default "/dev/ttyUSB0")
  -baud-rate int
        Serial baud rate (default 9600)
  -namespace string
        NATS topic namespace (default "gorai")
  -robot-name string
        Robot name (default "robot")
  -max-retries int
        Maximum connection retry attempts (default 30)
```

### GPS Logger

```bash
./bin/gps-logger -help

Options:
  -nats-url string
        NATS server URL (default "nats://localhost:4222")
  -namespace string
        NATS topic namespace (default "gorai")
  -robot-name string
        Robot name (default "robot")
  -max-retries int
        Maximum connection retry attempts (default 30)
  -verbose
        Enable verbose logging
```

## Environment Variables

Both programs support configuration via environment variables:

```bash
export NATS_URL="nats://my-nats-server:4222"
export GPS_DEVICE="/dev/ttyAMA0"
export GPS_BAUD_RATE="4800"
export GORAI_NAMESPACE="myboat"
export GORAI_ROBOT_NAME="sailboat-1"

./bin/gps-publisher
./bin/gps-logger
```

## Common GPS Serial Devices

| Platform | Device Path | Notes |
|----------|-------------|-------|
| **Raspberry Pi (USB)** | `/dev/ttyUSB0` | USB GPS receivers |
| **Raspberry Pi (GPIO)** | `/dev/ttyAMA0` or `/dev/serial0` | UART GPS on GPIO pins |
| **Linux (USB)** | `/dev/ttyUSB0` | USB GPS receivers |
| **macOS (USB)** | `/dev/cu.usbserial-*` | USB GPS receivers |

## Common Baud Rates

| Baud Rate | Use Case |
|-----------|----------|
| 4800 | Older GPS modules |
| 9600 | Most common (default) |
| 38400 | Higher update rates |
| 115200 | High-speed GPS modules |

## Verifying GPS Connection

### Check if GPS device exists

```bash
# Linux/Raspberry Pi
ls -l /dev/ttyUSB* /dev/ttyAMA* /dev/serial*

# macOS
ls -l /dev/cu.usbserial*
```

### Test GPS is outputting data

```bash
# Linux/Raspberry Pi
cat /dev/ttyUSB0

# macOS
cat /dev/cu.usbserial-XXXXXXXX

# You should see NMEA sentences like:
# $GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47
# $GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A
```

### Fix permissions (Linux)

```bash
# Add your user to dialout group
sudo usermod -a -G dialout $USER

# Or temporarily fix permissions
sudo chmod 666 /dev/ttyUSB0

# Log out and back in for group changes to take effect
```

## Development

### Format and lint

```bash
make fmt    # Format code
make vet    # Run go vet
make dev    # Format, vet, and build
```

### Run tests

```bash
make test
```

### Clean build artifacts

```bash
make clean
```

## Example Output

### GPS Publisher

```
2025-01-18T10:00:00Z Starting GPS Publisher...
2025-01-18T10:00:00Z   NATS URL: nats://localhost:4222
2025-01-18T10:00:00Z   Serial Device: /dev/ttyUSB0
2025-01-18T10:00:00Z   Baud Rate: 9600
2025-01-18T10:00:00Z   Namespace: gorai
2025-01-18T10:00:00Z   Robot Name: robot
2025-01-18T10:00:01Z Connected to NATS successfully
2025-01-18T10:00:02Z Opened serial port /dev/ttyUSB0 successfully
2025-01-18T10:00:02Z Publishing to topic: gorai.robot.gps.nmea
2025-01-18T10:00:02Z GPS Publisher running (Ctrl+C to stop)...
2025-01-18T10:01:42Z Published 100 GPS sentences (errors: 0)
2025-01-18T10:03:22Z Published 200 GPS sentences (errors: 0)
```

### GPS Logger

```
2025-01-18T10:00:05Z Starting GPS Logger...
2025-01-18T10:00:05Z   NATS URL: nats://localhost:4222
2025-01-18T10:00:05Z   Namespace: gorai
2025-01-18T10:00:05Z   Robot Name: robot
2025-01-18T10:00:05Z   Verbose: true
2025-01-18T10:00:06Z Connected to NATS successfully
2025-01-18T10:00:06Z Subscribing to topic: gorai.robot.gps.nmea
2025-01-18T10:00:06Z GPS Logger running (Ctrl+C to stop)...
2025-01-18T10:00:07Z [2025-01-18T10:00:07Z] $GPGGA,100007.00,3723.46587704,N,12202.26957864,W,2,6,1.2,18.893,M,-25.669,M,2.0,0031*4F (source: /dev/ttyUSB0)
2025-01-18T10:00:07Z   → Fix Quality Data (position, altitude, satellites)
2025-01-18T10:00:08Z [2025-01-18T10:00:08Z] $GPRMC,100008.00,A,3723.46587704,N,12202.26957864,W,0.0,0.0,180125,0.0,E,D*2B (source: /dev/ttyUSB0)
2025-01-18T10:00:08Z   → Recommended Minimum Data (position, speed, date/time)
```

## Troubleshooting

### Publisher can't open serial port

```bash
# Check device exists
ls -l /dev/ttyUSB0

# Check permissions
ls -l /dev/ttyUSB0
# Should show crw-rw---- or crw-rw-rw-

# Fix permissions
sudo chmod 666 /dev/ttyUSB0
# Or add user to dialout group (better)
sudo usermod -a -G dialout $USER
```

### Logger receives no messages

```bash
# Verify NATS is running
nats-server -v

# Check if publisher is running and publishing
# Look for "Published N GPS sentences" log messages

# Verify topic names match
# Publisher logs: "Publishing to topic: gorai.robot.gps.nmea"
# Logger logs: "Subscribing to topic: gorai.robot.gps.nmea"
```

### No GPS data from serial port

```bash
# Verify GPS is outputting data
cat /dev/ttyUSB0
# Should see NMEA sentences

# Check baud rate matches your GPS
# Try common rates: 4800, 9600, 38400, 115200
./bin/gps-publisher -baud-rate 4800
```

## Next Steps

- See [CLAUDE.md](CLAUDE.md) for complete architecture and K3s deployment
- Add Containerfiles for Docker/Podman builds
- Deploy to K3s cluster
- Add RDL integration with Gorai framework

## License

Apache 2.0 (same as Gorai)
