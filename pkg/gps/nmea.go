package gps

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// knotsToMetersPerSecond converts speed from knots to m/s.
const knotsToMetersPerSecond = 0.514444

// GGAData holds parsed data from a $GPGGA sentence.
type GGAData struct {
	Latitude       float64
	Longitude      float64
	FixQuality     int // 0=none, 1=GPS, 2=DGPS
	SatellitesUsed int
	HDOP           float64
	Altitude       float64 // meters
}

// RMCData holds parsed data from a $GPRMC sentence.
type RMCData struct {
	Latitude  float64
	Longitude float64
	SpeedKnots float64
	Heading    float64 // degrees
	Valid      bool    // A=valid, V=invalid
}

// ParseGGA parses a $GPGGA NMEA sentence.
// Returns nil and an error if the sentence cannot be parsed.
func ParseGGA(sentence string) (*GGAData, error) {
	fields := strings.Split(sentence, ",")
	if len(fields) < 15 {
		return nil, fmt.Errorf("GGA: expected at least 15 fields, got %d", len(fields))
	}

	// Verify sentence type
	if !strings.HasSuffix(fields[0], "GGA") {
		return nil, fmt.Errorf("GGA: unexpected sentence type %q", fields[0])
	}

	data := &GGAData{}

	// Latitude (field 2,3)
	if fields[2] != "" && fields[3] != "" {
		lat, err := parseCoordinate(fields[2], fields[3])
		if err != nil {
			return nil, fmt.Errorf("GGA latitude: %w", err)
		}
		data.Latitude = lat
	}

	// Longitude (field 4,5)
	if fields[4] != "" && fields[5] != "" {
		lon, err := parseCoordinate(fields[4], fields[5])
		if err != nil {
			return nil, fmt.Errorf("GGA longitude: %w", err)
		}
		data.Longitude = lon
	}

	// Fix quality (field 6)
	if fields[6] != "" {
		q, err := strconv.Atoi(fields[6])
		if err != nil {
			return nil, fmt.Errorf("GGA fix quality: %w", err)
		}
		data.FixQuality = q
	}

	// Satellites used (field 7)
	if fields[7] != "" {
		n, err := strconv.Atoi(fields[7])
		if err != nil {
			return nil, fmt.Errorf("GGA satellites: %w", err)
		}
		data.SatellitesUsed = n
	}

	// HDOP (field 8)
	if fields[8] != "" {
		h, err := strconv.ParseFloat(fields[8], 64)
		if err != nil {
			return nil, fmt.Errorf("GGA HDOP: %w", err)
		}
		data.HDOP = h
	}

	// Altitude (field 9)
	if fields[9] != "" {
		a, err := strconv.ParseFloat(fields[9], 64)
		if err != nil {
			return nil, fmt.Errorf("GGA altitude: %w", err)
		}
		data.Altitude = a
	}

	return data, nil
}

// ParseRMC parses a $GPRMC NMEA sentence.
func ParseRMC(sentence string) (*RMCData, error) {
	fields := strings.Split(sentence, ",")
	if len(fields) < 10 {
		return nil, fmt.Errorf("RMC: expected at least 10 fields, got %d", len(fields))
	}

	if !strings.HasSuffix(fields[0], "RMC") {
		return nil, fmt.Errorf("RMC: unexpected sentence type %q", fields[0])
	}

	data := &RMCData{}

	// Status (field 2)
	data.Valid = fields[2] == "A"

	// Latitude (field 3,4)
	if fields[3] != "" && fields[4] != "" {
		lat, err := parseCoordinate(fields[3], fields[4])
		if err != nil {
			return nil, fmt.Errorf("RMC latitude: %w", err)
		}
		data.Latitude = lat
	}

	// Longitude (field 5,6)
	if fields[5] != "" && fields[6] != "" {
		lon, err := parseCoordinate(fields[5], fields[6])
		if err != nil {
			return nil, fmt.Errorf("RMC longitude: %w", err)
		}
		data.Longitude = lon
	}

	// Speed in knots (field 7)
	if fields[7] != "" {
		s, err := strconv.ParseFloat(fields[7], 64)
		if err != nil {
			return nil, fmt.Errorf("RMC speed: %w", err)
		}
		data.SpeedKnots = s
	}

	// Heading (field 8)
	if fields[8] != "" {
		h, err := strconv.ParseFloat(fields[8], 64)
		if err != nil {
			return nil, fmt.Errorf("RMC heading: %w", err)
		}
		data.Heading = h
	}

	return data, nil
}

// SpeedToENU converts speed (knots) and heading (degrees) to ENU velocity (m/s).
// Returns east, north, up components.
func SpeedToENU(speedKnots, headingDegrees float64) (east, north, up float64) {
	speedMS := speedKnots * knotsToMetersPerSecond
	headingRad := headingDegrees * math.Pi / 180.0
	east = speedMS * math.Sin(headingRad)
	north = speedMS * math.Cos(headingRad)
	up = 0
	return
}

// ValidateChecksum validates the NMEA checksum of a sentence.
// Returns false if the checksum is missing or invalid.
func ValidateChecksum(sentence string) bool {
	if len(sentence) < 4 {
		return false
	}

	// Find the * separator
	starIdx := strings.LastIndex(sentence, "*")
	if starIdx < 0 {
		return false // No checksum present
	}

	// Extract the stated checksum
	if starIdx+3 > len(sentence) {
		return false
	}
	stated := sentence[starIdx+1 : starIdx+3]

	// Calculate expected checksum (XOR of chars between $ and *)
	body := sentence[1:starIdx] // skip leading $
	checksum := byte(0)
	for i := 0; i < len(body); i++ {
		checksum ^= body[i]
	}

	expected := fmt.Sprintf("%02X", checksum)
	return strings.EqualFold(stated, expected)
}

// parseCoordinate parses an NMEA coordinate (DDMM.MMMM or DDDMM.MMMM)
// with direction (N/S/E/W) into decimal degrees.
func parseCoordinate(value, direction string) (float64, error) {
	if value == "" {
		return 0, fmt.Errorf("empty coordinate value")
	}

	val, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid coordinate %q: %w", value, err)
	}

	// Split into degrees and minutes
	degrees := math.Floor(val / 100.0)
	minutes := val - (degrees * 100.0)
	decimal := degrees + (minutes / 60.0)

	// Apply direction
	switch direction {
	case "S", "W":
		decimal = -decimal
	case "N", "E":
		// positive
	default:
		return 0, fmt.Errorf("invalid direction %q", direction)
	}

	return decimal, nil
}
