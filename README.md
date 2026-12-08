# gorai-gps

A gorai module providing GPS/GNSS functionality through an NMEA 0183 serial reader with a built-in simulator.

> **North star: [../gorai/VISION.md](../gorai/VISION.md)** — under NCP (capabilities over NATS) a GPS is a sensor, hence a read-only **resource**: this module exposes a GPS resource (`state`/`data`/`event`) on the mesh, usable as a capability of a Composite Robot that spans many physical platforms.

## Components and Services

| Registration | Type | Model | Description |
|-------------|------|-------|-------------|
| Component | `gps` | `nmea` | Reads NMEA from serial/simulator, publishes to NATS, implements sensor.GPS |
| Service | `gps` | `logger` | Subscribes to GPS NATS subject, logs sentences |

## Usage

### Add to your robot project

```bash
go get github.com/emergingrobotics/gorai-gps
```

### Import in main.go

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

### Configure in robot.json

```json
{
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

## GPS Simulator

Set `device` to `/dev/gps-sim` to use the built-in simulator (no hardware needed):
- Start: Golden Gate Bridge (37.8199 N, 122.4783 W)
- Speed: 60 mph due east
- Generates GPRMC, GPGGA, GPGSA, GPGSV sentences at 1 Hz

## sensor.GPS Interface

The NMEA component implements `sensor.GPS`:
- `Position()` -- latitude, longitude, altitude
- `LinearVelocity()` -- ENU velocity in m/s
- `Accuracy()` -- horizontal/vertical accuracy from HDOP
- `Fix()` -- fix type (None, GPS, DGPS)
- `GetHeading()` -- course over ground
- `GetSatellitesUsed()` -- satellite count

## Configuration

### GPS Component

| Attribute | Type | Default | Description |
|-----------|------|---------|-------------|
| `device` | string | `/dev/gps-sim` | Serial device or `/dev/gps-sim` |
| `baud_rate` | integer | `9600` | Serial baud rate |
| `max_retries` | integer | `30` | Serial port open retries |
| `victoria_metrics_url` | string | (empty) | VictoriaMetrics push URL; empty disables push |
| `victoria_metrics_push_seconds` | integer | `10` | Push interval in seconds |
| `victoria_metrics_labels` | string | (empty) | Extra labels, e.g. `instance="gps"` |

### GPS Logger

| Attribute | Type | Default | Description |
|-----------|------|---------|-------------|
| `gps_name` | string | (required) | GPS component name to subscribe to |
| `verbose` | boolean | `false` | Log sentence type descriptions |
| `victoria_metrics_url` | string | (empty) | VictoriaMetrics push URL; empty disables push |
| `victoria_metrics_push_seconds` | integer | `10` | Push interval in seconds |
| `victoria_metrics_labels` | string | (empty) | Extra labels, e.g. `instance="gps-logger"` |

## Metrics

Metrics are **pushed** to VictoriaMetrics (not scraped) when a
`victoria_metrics_url` is configured on either the component or the service.
Push is process-global and started once regardless of how many gorai plugins
enable it. Exposed series: `gorai_gps_sentences_published_total`,
`gorai_gps_publish_errors_total`, `gorai_gps_uptime_seconds`,
`gorai_gps_logger_messages_received_total`, `gorai_gps_logger_errors_total`.
Rationale and wiring: [../gorai-docs/observability-victoriametrics.md](../gorai-docs/observability-victoriametrics.md).

## Development

```bash
make build      # Verify compilation
make test       # Run all tests
make test-race  # Run with race detector
make lint       # Run go vet
make clean      # Remove artifacts
```
