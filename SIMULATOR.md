# GPS Simulator

The GPS publisher includes a built-in simulator for testing without GPS hardware.

## Quick Start

The simulator is automatically activated when you use the special device path `/dev/gps-sim`:

```bash
# Terminal 1: Start NATS
nats-server

# Terminal 2: Run publisher with simulator
./bin/gps-publisher -device /dev/gps-sim

# Terminal 3: Run logger
./bin/gps-logger -verbose
```

## Simulation Parameters

The simulator generates realistic GPS data with the following parameters:

| Parameter | Value | Description |
|-----------|-------|-------------|
| **Start Location** | Golden Gate Bridge, SF | 37.8199° N, 122.4783° W |
| **Start Time** | Jan 1, 2026 00:00:00 UTC | Simulation time starts here |
| **Speed** | 60 mph (52.14 knots) | Constant speed |
| **Heading** | 90° (due east) | Moving in a straight line |
| **Altitude** | 0 meters (ground level) | Sea level |
| **Update Rate** | 1 Hz (1 per second) | One position update per second |

## Generated NMEA Sentences

The simulator generates the following NMEA sentences:

### GPGSV - Satellites in View
Generated every 5 seconds. Shows 12 satellites in a realistic constellation:

```
$GPGSV,3,1,12,02,65,144,,16,64,261,,17,61,247,,26,61,255,*79
$GPGSV,3,2,12,25,43,290,,19,41,097,,05,29,105,,12,28,145,*70
$GPGSV,3,3,12,04,27,060,,30,21,326,,11,19,079,,14,16,356,*7E
```

Satellite constellation:
- PRN 2, 16, 17, 26: High elevation (>60°) - excellent signal
- PRN 25, 19: Medium elevation (40-45°) - good signal
- PRN 5, 12, 4: Low-medium elevation (27-29°) - acceptable signal
- PRN 30, 11, 14: Low elevation (16-21°) - weak signal

### GPRMC - Recommended Minimum Navigation
Generated every second. Contains position, speed, course, date/time:

```
$GPRMC,000000.000,A,3749.1940,N,12228.6980,W,52.1,90.0,010126,,,A*5A
```

Fields:
- Time: 00:00:00.000 UTC (increments each second)
- Status: A (valid fix)
- Latitude: 37°49.1940' N (DDMM.MMMM format)
- Longitude: 122°28.6980' W (DDDMM.MMMM format)
- Speed: 52.1 knots (60 mph)
- Course: 90.0° (due east)
- Date: 01/01/26 (Jan 1, 2026)

### GPGGA - Fix Data
Generated every second. Contains position, fix quality, altitude:

```
$GPGGA,000001.000,3749.1941,N,12228.6979,W,1,08,1.2,0.0,M,-25.6,M,,*64
```

Fields:
- Time: 00:00:01.000 UTC
- Position: Updates based on speed and heading
- Fix quality: 1 (GPS fix)
- Satellites tracked: 8
- HDOP: 1.2 (good accuracy)
- Altitude: 0.0 M (ground level)
- Geoid separation: -25.6 M (typical for SF area)

### GPGSA - Satellite Status & DOP
Generated every second. Shows active satellites and dilution of precision:

```
$GPGSA,A,3,02,16,17,26,25,19,05,12,,,,2.5,1.3,2.1*3E
```

Fields:
- Mode: A (automatic)
- Fix type: 3 (3D fix)
- Active satellites: PRN 02, 16, 17, 26, 25, 19, 05, 12
- PDOP: 2.5 (position dilution)
- HDOP: 1.3 (horizontal dilution)
- VDOP: 2.1 (vertical dilution)

## Position Updates

The simulator calculates position updates using great circle navigation:

```
Starting position: 37.8199° N, 122.4783° W (Golden Gate Bridge)
Speed: 52.14 knots (60 mph)
Heading: 90° (due east)

After 1 hour (3600 seconds):
- Distance traveled: 60 miles = 52.14 nautical miles
- New position: ~37.8199° N, 121.6° W (near Antioch, CA)

After 2 hours:
- Distance traveled: 120 miles
- New position: ~37.8199° N, 120.7° W (near Sacramento area)
```

Position calculation formula:
```
lat2 = asin(sin(lat1) * cos(d) + cos(lat1) * sin(d) * cos(heading))
lon2 = lon1 + atan2(sin(heading) * sin(d) * cos(lat1), cos(d) - sin(lat1) * sin(lat2))

where:
  d = distance / earth_radius (angular distance in radians)
  earth_radius = 3440.065 nautical miles
```

## Example Output

### Publisher Log

```
2025-01-18T14:00:00Z Starting GPS Publisher...
2025-01-18T14:00:00Z   NATS URL: nats://localhost:4222
2025-01-18T14:00:00Z   Serial Device: /dev/gps-sim
2025-01-18T14:00:00Z   Baud Rate: 9600
2025-01-18T14:00:00Z   Namespace: gorai
2025-01-18T14:00:00Z   Robot Name: robot
2025-01-18T14:00:01Z Connected to NATS successfully
2025-01-18T14:00:01Z Publishing to subject: gorai.robot.gps.nmea
2025-01-18T14:00:01Z Using GPS simulator (device: /dev/gps-sim)
2025-01-18T14:00:01Z Simulation: Starting at Golden Gate Bridge, moving east at 60 mph
2025-01-18T14:00:01Z Start time: 2026-01-01 00:00:00 UTC
2025-01-18T14:00:01Z GPS Simulator running (Ctrl+C to stop)...
2025-01-18T14:00:51Z Published 50 GPS sentences (errors: 0)
2025-01-18T14:01:41Z Published 100 GPS sentences (errors: 0)
```

### Logger Output (Verbose)

```
2025-01-18T14:00:05Z Starting GPS Logger...
2025-01-18T14:00:05Z   NATS URL: nats://localhost:4222
2025-01-18T14:00:05Z   Namespace: gorai
2025-01-18T14:00:05Z   Robot Name: robot
2025-01-18T14:00:05Z   Verbose: true
2025-01-18T14:00:06Z Connected to NATS successfully
2025-01-18T14:00:06Z Subscribing to subject: gorai.robot.gps.nmea
2025-01-18T14:00:06Z GPS Logger running (Ctrl+C to stop)...
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPGSV,3,1,12,02,65,144,,16,64,261,,17,61,247,,26,61,255,*79 (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Satellites in View (satellite info)
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPGSV,3,2,12,25,43,290,,19,41,097,,05,29,105,,12,28,145,*70 (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Satellites in View (satellite info)
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPGSV,3,3,12,04,27,060,,30,21,326,,11,19,079,,14,16,356,*7E (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Satellites in View (satellite info)
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPRMC,000000.000,A,3749.1940,N,12228.6980,W,52.1,90.0,010126,,,A*5A (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Recommended Minimum Data (position, speed, date/time)
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPGGA,000000.000,3749.1940,N,12228.6980,W,1,08,1.2,0.0,M,-25.6,M,,*64 (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Fix Quality Data (position, altitude, satellites)
2025-01-18T14:00:07Z [2025-01-18T14:00:07Z] $GPGSA,A,3,02,16,17,26,25,19,05,12,,,,,2.5,1.3,2.1*3E (source: /dev/gps-sim)
2025-01-18T14:00:07Z   → Satellite Status (active satellites, DOP)
```

## Verifying Position Updates

You can verify the position is updating by watching the latitude/longitude in the GPRMC and GPGGA sentences:

```bash
# Run logger without verbose to see just coordinates
./bin/gps-logger | grep GPRMC

# You'll see longitude (West) decreasing as the position moves east:
# $GPRMC,000000.000,A,3749.1940,N,12228.6980,W,...  (start)
# $GPRMC,000060.000,A,3749.1940,N,12227.8324,W,...  (after 1 minute)
# $GPRMC,000120.000,A,3749.1940,N,12226.9668,W,...  (after 2 minutes)
```

Each minute at 60 mph:
- Distance: 1 mile
- Longitude change: ~0.0144° west (moving east, so value decreases)

## Testing Specific Scenarios

### Test Parser Implementation

The simulator is perfect for testing GPS parsers:

```go
// Example: Parse GPRMC sentence
if strings.HasPrefix(sentence, "$GPRMC") {
    fields := strings.Split(sentence, ",")

    time := fields[1]        // 000000.000
    status := fields[2]      // A
    lat := fields[3]         // 3749.1940
    latDir := fields[4]      // N
    lon := fields[5]         // 12228.6980
    lonDir := fields[6]      // W
    speed := fields[7]       // 52.1
    course := fields[8]      // 90.0
    date := fields[9]        // 010126

    // Parse and use...
}
```

### Test Performance

The simulator generates ~4-5 sentences per second (1 set per second):

```bash
# Count sentences per minute
./bin/gps-logger | grep "^\[" | wc -l
# Expected: ~240-300 sentences per minute
```

### Test Different Namespaces

```bash
# Boat namespace
./bin/gps-publisher -device /dev/gps-sim -namespace myboat -robot-name sailboat-1

# Subscribe to boat data
./bin/gps-logger -namespace myboat -robot-name sailboat-1
```

## NMEA Checksum Validation

All generated sentences include proper NMEA checksums. To verify:

```python
def verify_nmea_checksum(sentence):
    """Verify NMEA sentence checksum"""
    if not sentence.startswith('$'):
        return False

    # Split sentence and checksum
    parts = sentence[1:].split('*')
    if len(parts) != 2:
        return False

    data, checksum = parts

    # Calculate checksum (XOR of all characters)
    calc_checksum = 0
    for char in data:
        calc_checksum ^= ord(char)

    # Compare
    return f"{calc_checksum:02X}" == checksum.upper()

# Test
sentence = "$GPRMC,000000.000,A,3749.1940,N,12228.6980,W,52.1,90.0,010126,,,A*5A"
print(verify_nmea_checksum(sentence))  # True
```

## Advantages Over Physical Simulator

1. **No Hardware Required** - Works anywhere, no USB GPS needed
2. **Repeatable** - Same starting conditions every time
3. **Known Ground Truth** - Exact speed, heading, and position known
4. **Fast Testing** - No waiting for GPS fix or satellite acquisition
5. **Controllable** - Predictable behavior for automated tests
6. **Free** - No need to buy GPS hardware for development

## Limitations

1. **No Signal Loss Simulation** - Always has a perfect fix
2. **Fixed Constellation** - Satellite positions don't change over time
3. **Linear Motion Only** - Moves in a straight line (no turns)
4. **No Multipath Effects** - Perfect signal reception
5. **No Speed Variation** - Constant 60 mph

These limitations make it suitable for testing GPS parsers and data pipelines, but not for testing satellite acquisition, signal loss recovery, or navigation algorithms.

## Integration with Gorai

The simulator works seamlessly with the Gorai framework. In your robot configuration:

```json
{
  "components": [
    {
      "name": "main_gps",
      "type": "gps",
      "model": "nmea_serial",
      "attributes": {
        "serial_port": "/dev/gps-sim",
        "baud_rate": 9600
      }
    }
  ]
}
```

Or for containerized deployment, use environment variable:

```yaml
env:
- name: GPS_DEVICE
  value: "/dev/gps-sim"
```

## Troubleshooting

### Simulator not activating

Make sure the device path is exactly `/dev/gps-sim`:

```bash
# Correct
./bin/gps-publisher -device /dev/gps-sim

# Wrong
./bin/gps-publisher -device /dev/gps-simulator
./bin/gps-publisher -device gps-sim
```

### Position not changing

The position updates every second. Watch for longitude decreasing (moving east):

```bash
./bin/gps-logger | grep GPRMC
# Watch the 5th field (longitude) - should decrease over time
```

### NATS connection issues

Make sure NATS server is running:

```bash
nats-server
```

## Next Steps

- Parse NMEA sentences in your application
- Store GPS track using NATS JetStream
- Implement geofencing alerts
- Create navigation waypoint system
- Deploy to K3s with simulator for testing
