package nmea

import (
	"testing"

	"github.com/emergingrobotics/gorai/pkg/registry"
)

func TestGPSConfigDefaults(t *testing.T) {
	conf := registry.Config{}

	cfg, err := ParseGPSConfig(conf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Device != "/dev/gps-sim" {
		t.Errorf("Device = %q, want %q", cfg.Device, "/dev/gps-sim")
	}
	if cfg.BaudRate != 9600 {
		t.Errorf("BaudRate = %d, want 9600", cfg.BaudRate)
	}
	if cfg.MaxRetries != 30 {
		t.Errorf("MaxRetries = %d, want 30", cfg.MaxRetries)
	}
}

func TestGPSConfigCustom(t *testing.T) {
	conf := registry.Config{
		"attributes": map[string]any{
			"device":      "/dev/ttyUSB0",
			"baud_rate":   float64(4800),
			"max_retries": float64(10),
		},
	}

	cfg, err := ParseGPSConfig(conf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Device != "/dev/ttyUSB0" {
		t.Errorf("Device = %q, want %q", cfg.Device, "/dev/ttyUSB0")
	}
	if cfg.BaudRate != 4800 {
		t.Errorf("BaudRate = %d, want 4800", cfg.BaudRate)
	}
	if cfg.MaxRetries != 10 {
		t.Errorf("MaxRetries = %d, want 10", cfg.MaxRetries)
	}
}

func TestGPSConfigFlat(t *testing.T) {
	conf := registry.Config{
		"name":       "main-gps",
		"robot_name": "my-robot",
		"device":     "/dev/ttyAMA0",
		"baud_rate":  float64(115200),
	}

	cfg, err := ParseGPSConfig(conf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Device != "/dev/ttyAMA0" {
		t.Errorf("Device = %q, want %q", cfg.Device, "/dev/ttyAMA0")
	}
	if cfg.BaudRate != 115200 {
		t.Errorf("BaudRate = %d, want 115200", cfg.BaudRate)
	}
}

func TestGPSConfigInvalidBaudRate(t *testing.T) {
	conf := registry.Config{
		"attributes": map[string]any{
			"baud_rate": float64(0),
		},
	}

	_, err := ParseGPSConfig(conf)
	if err == nil {
		t.Fatal("expected error for baud_rate=0")
	}
}
