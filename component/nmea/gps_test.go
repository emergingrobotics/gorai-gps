package nmea

import (
	"context"
	"testing"

	"github.com/emergingrobotics/gorai/components/sensor"
	"github.com/emergingrobotics/gorai/pkg/registry"
	"github.com/emergingrobotics/gorai/pkg/resource"
)

func TestGPSRegistration(t *testing.T) {
	_, err := registry.LookupComponent("gps", "nmea")
	if err != nil {
		t.Fatalf("expected gps/nmea to be registered: %v", err)
	}
}

func newTestGPS(t *testing.T) *GPS {
	t.Helper()
	conf := registry.Config{
		"name":       "test-gps",
		"robot_name": "test-robot",
		"device":     "/dev/gps-sim",
	}

	raw, err := New(context.Background(), nil, conf)
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	gps, ok := raw.(*GPS)
	if !ok {
		t.Fatalf("New() returned %T, want *GPS", raw)
	}
	return gps
}

func TestGPSName(t *testing.T) {
	gps := newTestGPS(t)
	name := gps.Name()

	if name.Namespace != "gorai" {
		t.Errorf("Namespace = %q, want %q", name.Namespace, "gorai")
	}
	if name.Type != "component" {
		t.Errorf("Type = %q, want %q", name.Type, "component")
	}
	if name.Subtype != "gps" {
		t.Errorf("Subtype = %q, want %q", name.Subtype, "gps")
	}
	if name.Name != "test-gps" {
		t.Errorf("Name = %q, want %q", name.Name, "test-gps")
	}
}

func TestGPSDoCommandPing(t *testing.T) {
	gps := newTestGPS(t)
	result, err := gps.DoCommand(context.Background(), map[string]any{"command": "ping"})
	if err != nil {
		t.Fatalf("DoCommand(ping) failed: %v", err)
	}
	if result["response"] != "pong" {
		t.Errorf("response = %v, want %q", result["response"], "pong")
	}
}

func TestGPSDoCommandStatus(t *testing.T) {
	gps := newTestGPS(t)
	result, err := gps.DoCommand(context.Background(), map[string]any{"command": "status"})
	if err != nil {
		t.Fatalf("DoCommand(status) failed: %v", err)
	}
	if result["running"] != false {
		t.Errorf("running = %v, want false", result["running"])
	}
}

func TestGPSDoCommandGetConfig(t *testing.T) {
	gps := newTestGPS(t)
	result, err := gps.DoCommand(context.Background(), map[string]any{"command": "get_config"})
	if err != nil {
		t.Fatalf("DoCommand(get_config) failed: %v", err)
	}
	if result["device"] != "/dev/gps-sim" {
		t.Errorf("device = %v, want %q", result["device"], "/dev/gps-sim")
	}
	if result["simulator"] != true {
		t.Errorf("simulator = %v, want true", result["simulator"])
	}
}

func TestGPSDoCommandGetStatistics(t *testing.T) {
	gps := newTestGPS(t)
	result, err := gps.DoCommand(context.Background(), map[string]any{"command": "get_statistics"})
	if err != nil {
		t.Fatalf("DoCommand(get_statistics) failed: %v", err)
	}
	if result["lines_published"] != int64(0) {
		t.Errorf("lines_published = %v, want 0", result["lines_published"])
	}
}

func TestGPSDoCommandUnknown(t *testing.T) {
	gps := newTestGPS(t)
	_, err := gps.DoCommand(context.Background(), map[string]any{"command": "nonexistent"})
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}

func TestGPSCloseIdempotent(t *testing.T) {
	gps := newTestGPS(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := gps.Start(ctx); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	if err := gps.Close(context.Background()); err != nil {
		t.Fatalf("first Close() failed: %v", err)
	}
	if err := gps.Close(context.Background()); err != nil {
		t.Fatalf("second Close() failed: %v", err)
	}
}

func TestGPSPositionInitial(t *testing.T) {
	gps := newTestGPS(t)
	lat, lng, alt, err := gps.Position(context.Background())
	if err != nil {
		t.Fatalf("Position() failed: %v", err)
	}
	// Before start, all zeros
	if lat != 0 || lng != 0 || alt != 0 {
		t.Errorf("Position = (%f, %f, %f), want (0, 0, 0) before start", lat, lng, alt)
	}
}

func TestGPSReadings(t *testing.T) {
	gps := newTestGPS(t)
	readings, err := gps.Readings(context.Background())
	if err != nil {
		t.Fatalf("Readings() failed: %v", err)
	}

	expectedKeys := []string{"latitude", "longitude", "altitude", "heading", "speed_knots", "fix", "satellites_used", "horizontal_accuracy", "vertical_accuracy"}
	for _, key := range expectedKeys {
		if _, ok := readings[key]; !ok {
			t.Errorf("missing key %q in Readings", key)
		}
	}
}

func TestGPSResourceInterface(t *testing.T) {
	gps := newTestGPS(t)
	var _ resource.Resource = gps
}

func TestGPSSensorInterface(t *testing.T) {
	gps := newTestGPS(t)
	var _ sensor.GPS = gps
}
