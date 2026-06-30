package gps

import (
	"encoding/json"
	"testing"
	"time"
)

func TestGPSMessageMarshalJSON(t *testing.T) {
	ts := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	msg := GPSMessage{
		Sentence:  "$GPGGA,120000,3749.1940,N,12228.6988,W,1,08,1.2,0.0,M,-25.6,M,,*63",
		Timestamp: ts,
		Source:    "/dev/gps-sim",
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal to map failed: %v", err)
	}

	for _, field := range []string{"sentence", "timestamp", "source"} {
		if _, ok := raw[field]; !ok {
			t.Errorf("missing JSON field %q", field)
		}
	}
}

func TestGPSMessageRoundTrip(t *testing.T) {
	ts := time.Date(2026, 4, 12, 10, 30, 0, 0, time.UTC)
	original := GPSMessage{
		Sentence:  "$GPRMC,103000,A,3749.1940,N,12228.6988,W,52.1,90.0,120426,,,A*68",
		Timestamp: ts,
		Source:    "/dev/ttyUSB0",
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded GPSMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if decoded.Sentence != original.Sentence {
		t.Errorf("Sentence mismatch")
	}
	if decoded.Source != original.Source {
		t.Errorf("Source mismatch")
	}
	if !decoded.Timestamp.Equal(original.Timestamp) {
		t.Errorf("Timestamp mismatch")
	}
}
