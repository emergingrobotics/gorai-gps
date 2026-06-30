# Testing Guide

This guide shows you how to test the GPS service without GPS hardware.

## Option 1: Quick Test with Named Pipes (Linux/macOS)

This is the simplest way to test without GPS hardware.

### Terminal 1: Create a named pipe and send test data

```bash
# Create a named pipe
mkfifo /tmp/gps-test

# Send test NMEA sentences (this will block until someone reads)
cat > /tmp/gps-test << 'EOF'
$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*7C
$GPRMC,123519,A,3723.4659,N,12202.2696,W,0.0,0.0,180125,,,A*68
$GPGSA,A,3,04,05,,09,12,,,24,,,,,2.5,1.3,2.1*39
$GPGSV,2,1,08,01,40,083,46,02,17,308,41,12,07,344,39,14,22,228,45*75
EOF
```

### Terminal 2: Start NATS server

```bash
nats-server
```

### Terminal 3: Run GPS publisher

```bash
./bin/gps-publisher -device /tmp/gps-test
```

### Terminal 4: Run GPS logger

```bash
./bin/gps-logger -verbose
```

You should see the GPS sentences being published and logged.

## Option 2: Automated Test with socat

Use the provided test script to simulate continuous GPS data.

### Terminal 1: Run GPS simulator

```bash
./test-gps-simulator.sh
```

This will:
- Create two virtual serial ports
- Send fake NMEA sentences every second
- Display instructions for testing

### Terminal 2: Start NATS server

```bash
nats-server
```

### Terminal 3: Run GPS publisher

```bash
./bin/gps-publisher -device /tmp/gps-receiver
```

### Terminal 4: Run GPS logger

```bash
./bin/gps-logger -verbose
```

## Option 3: Test with Real GPS Hardware

If you have a USB GPS receiver:

### Terminal 1: Check your GPS device

```bash
# List serial devices
ls -l /dev/tty*

# Common GPS devices:
# - /dev/ttyUSB0  (USB GPS on Linux)
# - /dev/ttyAMA0  (GPIO UART on Raspberry Pi)
# - /dev/cu.usbserial-* (USB on macOS)

# Verify GPS is outputting data
cat /dev/ttyUSB0
# Press Ctrl+C after verifying you see NMEA sentences
```

### Terminal 2: Start NATS server

```bash
nats-server
```

### Terminal 3: Run GPS publisher

```bash
# Default device (/dev/ttyUSB0, 9600 baud)
./bin/gps-publisher

# Or specify device and baud rate
./bin/gps-publisher -device /dev/ttyAMA0 -baud-rate 4800
```

### Terminal 4: Run GPS logger

```bash
./bin/gps-logger -verbose
```

## Verifying It Works

### Publisher Output

You should see:

```
2025-01-18T13:00:00Z Starting GPS Publisher...
2025-01-18T13:00:00Z   NATS URL: nats://localhost:4222
2025-01-18T13:00:00Z   Serial Device: /tmp/gps-receiver
2025-01-18T13:00:00Z   Baud Rate: 9600
2025-01-18T13:00:00Z   Namespace: gorai
2025-01-18T13:00:00Z   Robot Name: robot
2025-01-18T13:00:01Z Connected to NATS successfully
2025-01-18T13:00:02Z Opened serial port /tmp/gps-receiver successfully
2025-01-18T13:00:02Z Publishing to subject: gorai.robot.gps.nmea
2025-01-18T13:00:02Z GPS Publisher running (Ctrl+C to stop)...
2025-01-18T13:01:42Z Published 100 GPS sentences (errors: 0)
```

### Logger Output

You should see:

```
2025-01-18T13:00:05Z Starting GPS Logger...
2025-01-18T13:00:05Z   NATS URL: nats://localhost:4222
2025-01-18T13:00:05Z   Namespace: gorai
2025-01-18T13:00:05Z   Robot Name: robot
2025-01-18T13:00:05Z   Verbose: true
2025-01-18T13:00:06Z Connected to NATS successfully
2025-01-18T13:00:06Z Subscribing to subject: gorai.robot.gps.nmea
2025-01-18T13:00:06Z GPS Logger running (Ctrl+C to stop)...
2025-01-18T13:00:07Z [2025-01-18T13:00:07Z] $GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*7C (source: /tmp/gps-receiver)
2025-01-18T13:00:07Z   → Fix Quality Data (position, altitude, satellites)
2025-01-18T13:00:08Z [2025-01-18T13:00:08Z] $GPRMC,123519,A,3723.4659,N,12202.2696,W,0.0,0.0,180125,,,A*68 (source: /tmp/gps-receiver)
2025-01-18T13:00:08Z   → Recommended Minimum Data (position, speed, date/time)
```

## Troubleshooting

### Publisher can't connect to NATS

```bash
# Check if NATS is running
ps aux | grep nats-server

# Try starting NATS with verbose output
nats-server -DV
```

### Publisher can't open serial device

```bash
# Check if device exists
ls -l /tmp/gps-receiver  # for test
ls -l /dev/ttyUSB0       # for real GPS

# Check permissions
sudo chmod 666 /dev/ttyUSB0

# Or add user to dialout group (better)
sudo usermod -a -G dialout $USER
# Log out and back in
```

### Logger receives no messages

```bash
# Verify NATS is running
nats-server -v

# Check if subjects match
# Publisher: "Publishing to subject: gorai.robot.gps.nmea"
# Logger:    "Subscribing to subject: gorai.robot.gps.nmea"

# Use NATS CLI to debug
nats sub "gorai.>"  # Subscribe to all gorai subjects
```

### Named pipe hangs

```bash
# Named pipes are blocking - the writer waits for a reader

# Solution 1: Start publisher before sending data
# Terminal 1: ./bin/gps-publisher -device /tmp/gps-test
# Terminal 2: cat test-data.txt > /tmp/gps-test

# Solution 2: Use the socat test script instead
./test-gps-simulator.sh
```

## Sample NMEA Data File

Create `test-data.txt` with sample NMEA sentences:

```
$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*7C
$GPRMC,123519,A,3723.4659,N,12202.2696,W,0.0,0.0,180125,,,A*68
$GPGSA,A,3,04,05,,09,12,,,24,,,,,2.5,1.3,2.1*39
$GPGSV,2,1,08,01,40,083,46,02,17,308,41,12,07,344,39,14,22,228,45*75
$GPGLL,3723.4659,N,12202.2696,W,123519,A,A*5C
$GPVTG,054.7,T,034.4,M,005.5,N,010.2,K,A*2E
```

Then test with:

```bash
mkfifo /tmp/gps-test
./bin/gps-publisher -device /tmp/gps-test &
cat test-data.txt > /tmp/gps-test
```

## Next Steps

Once command-line testing works:
1. Build container images (see CLAUDE.md)
2. Deploy to K3s cluster
3. Test with real GPS hardware on Raspberry Pi
4. Integrate with Gorai framework using RDL

## Common GPS Test Coordinates

Use these coordinates for testing:

| Location | Latitude | Longitude | NMEA Format |
|----------|----------|-----------|-------------|
| San Francisco, CA | 37.7749° N | 122.4194° W | `3723.4659,N,12202.2696,W` |
| New York, NY | 40.7128° N | 74.0060° W | `4042.7680,N,07400.3600,W` |
| London, UK | 51.5074° N | 0.1278° W | `5130.4440,N,00007.6680,W` |
| Sydney, Australia | 33.8688° S | 151.2093° E | `3352.1280,S,15112.5580,E` |

Convert decimal degrees to NMEA DDMM.MMMM format:
- Latitude: DD * 100 + MM.MMMM
- Longitude: DDD * 100 + MM.MMMM
