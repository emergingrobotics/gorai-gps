# Deferred Review Findings

**Date:** 2026-04-12

## Deferred Items

### 1. Reconfigure Does Not Restart Reader (CRITICAL from design review)

**Rationale:** Same pattern as gorai-time. Reconfigure updates the config struct but doesn't restart the serial reader goroutine. Restarting a serial connection mid-flight is complex and error-prone. Changing the device path or baud rate requires a service restart. This matches the behavior of the archived gorai component (`archive/components/serial/gps.go:147`).

### 2. NMEA Value Range Validation (MEDIUM from security review)

**Rationale:** Parsed NMEA values (lat, lon, speed, heading) are not range-checked. Invalid values from a malfunctioning GPS receiver would propagate. In practice, the sensor.GPS interface consumers should handle out-of-range values. Adding clamping could mask hardware faults.

### 3. Prometheus Metric Collision on Multiple Instances (LOW)

**Rationale:** Same as gorai-time -- standard Go Prometheus practice.

### 4. Device Path Validation (MEDIUM from security review)

**Rationale:** The device path is passed from RDL config (trusted input from robot.json). Adding a `/dev/` prefix check would break legitimate use cases (named pipes for testing, /tmp/gps-test). The serial library handles invalid paths with errors.

### 5. Namespace/robot_name Precedence (HIGH from design review)

**Rationale:** The last-wins precedence (namespace -> robot_name -> robot_id) matches how all gorai modules handle it. The framework typically injects robot_name. This is consistent with gorai-time.
