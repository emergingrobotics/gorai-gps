package gps

import (
	"math"
	"testing"
)

const floatTolerance = 0.0001

func TestParseGGA(t *testing.T) {
	sentence := "$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*7C"

	data, err := ParseGGA(sentence)
	if err != nil {
		t.Fatalf("ParseGGA failed: %v", err)
	}

	// 37 degrees 23.4659 minutes N = 37.391098
	if math.Abs(data.Latitude-37.391098) > floatTolerance {
		t.Errorf("Latitude = %f, want ~37.3911", data.Latitude)
	}
	// 122 degrees 02.2696 minutes W = -122.037827
	if math.Abs(data.Longitude-(-122.037827)) > floatTolerance {
		t.Errorf("Longitude = %f, want ~-122.0378", data.Longitude)
	}
	if data.FixQuality != 1 {
		t.Errorf("FixQuality = %d, want 1", data.FixQuality)
	}
	if data.SatellitesUsed != 8 {
		t.Errorf("SatellitesUsed = %d, want 8", data.SatellitesUsed)
	}
	if math.Abs(data.HDOP-0.9) > floatTolerance {
		t.Errorf("HDOP = %f, want 0.9", data.HDOP)
	}
	if math.Abs(data.Altitude-18.893) > floatTolerance {
		t.Errorf("Altitude = %f, want 18.893", data.Altitude)
	}
}

func TestParseGGAInvalidType(t *testing.T) {
	sentence := "$GPRMC,123519,A,3723.4659,N,12202.2696,W,0.0,0.0,180125,,,A*68"
	_, err := ParseGGA(sentence)
	if err == nil {
		t.Fatal("expected error for non-GGA sentence")
	}
}

func TestParseGGATooFewFields(t *testing.T) {
	sentence := "$GPGGA,123519,3723.4659"
	_, err := ParseGGA(sentence)
	if err == nil {
		t.Fatal("expected error for too few fields")
	}
}

func TestParseRMC(t *testing.T) {
	sentence := "$GPRMC,123519,A,3723.4659,N,12202.2696,W,52.1,90.0,180125,,,A*68"

	data, err := ParseRMC(sentence)
	if err != nil {
		t.Fatalf("ParseRMC failed: %v", err)
	}

	if !data.Valid {
		t.Error("expected Valid=true")
	}
	if math.Abs(data.Latitude-37.391098) > floatTolerance {
		t.Errorf("Latitude = %f, want ~37.3911", data.Latitude)
	}
	if math.Abs(data.Longitude-(-122.037827)) > floatTolerance {
		t.Errorf("Longitude = %f, want ~-122.0378", data.Longitude)
	}
	if math.Abs(data.SpeedKnots-52.1) > floatTolerance {
		t.Errorf("SpeedKnots = %f, want 52.1", data.SpeedKnots)
	}
	if math.Abs(data.Heading-90.0) > floatTolerance {
		t.Errorf("Heading = %f, want 90.0", data.Heading)
	}
}

func TestParseRMCInvalid(t *testing.T) {
	sentence := "$GPRMC,123519,V,,,,,,,180125,,,N*68"

	data, err := ParseRMC(sentence)
	if err != nil {
		t.Fatalf("ParseRMC failed: %v", err)
	}

	if data.Valid {
		t.Error("expected Valid=false for V status")
	}
}

func TestSpeedToENU(t *testing.T) {
	// 52.14 knots heading 90 degrees (due east)
	east, north, up := SpeedToENU(52.14, 90.0)

	expectedEast := 52.14 * knotsToMetersPerSecond // ~26.82 m/s
	if math.Abs(east-expectedEast) > 0.01 {
		t.Errorf("east = %f, want ~%f", east, expectedEast)
	}
	if math.Abs(north) > 0.01 {
		t.Errorf("north = %f, want ~0", north)
	}
	if up != 0 {
		t.Errorf("up = %f, want 0", up)
	}
}

func TestSpeedToENUNorth(t *testing.T) {
	east, north, _ := SpeedToENU(10.0, 0.0) // due north
	if math.Abs(east) > 0.01 {
		t.Errorf("east = %f, want ~0 for north heading", east)
	}
	expectedNorth := 10.0 * knotsToMetersPerSecond
	if math.Abs(north-expectedNorth) > 0.01 {
		t.Errorf("north = %f, want ~%f", north, expectedNorth)
	}
}

func TestValidateChecksum(t *testing.T) {
	tests := []struct {
		name     string
		sentence string
		valid    bool
	}{
		{"valid GGA", "$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*47", true},
		{"invalid checksum", "$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*FF", false},
		{"no checksum", "$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,", false},
		{"too short", "$GP", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateChecksum(tt.sentence); got != tt.valid {
				t.Errorf("ValidateChecksum = %v, want %v", got, tt.valid)
			}
		})
	}
}

func TestParseCoordinateNorth(t *testing.T) {
	// 37 degrees 49.1940 minutes N
	val, err := parseCoordinate("3749.1940", "N")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if math.Abs(val-37.819900) > floatTolerance {
		t.Errorf("got %f, want ~37.8199", val)
	}
}

func TestParseCoordinateWest(t *testing.T) {
	// 122 degrees 28.6988 minutes W
	val, err := parseCoordinate("12228.6988", "W")
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if math.Abs(val-(-122.478313)) > floatTolerance {
		t.Errorf("got %f, want ~-122.4783", val)
	}
}
