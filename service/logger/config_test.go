package logger

import (
	"testing"

	"github.com/emergingrobotics/gorai/pkg/registry"
)

func TestLoggerConfigGPSName(t *testing.T) {
	conf := registry.Config{
		"attributes": map[string]any{
			"gps_name": "main-gps",
			"verbose":  true,
		},
	}

	cfg, err := ParseLoggerConfig(conf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.GPSName != "main-gps" {
		t.Errorf("GPSName = %q, want %q", cfg.GPSName, "main-gps")
	}
	if !cfg.Verbose {
		t.Error("Verbose = false, want true")
	}
}

func TestLoggerConfigFlat(t *testing.T) {
	conf := registry.Config{
		"name":     "gps-log",
		"gps_name": "main-gps",
		"verbose":  false,
	}

	cfg, err := ParseLoggerConfig(conf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.GPSName != "main-gps" {
		t.Errorf("GPSName = %q, want %q", cfg.GPSName, "main-gps")
	}
}

func TestLoggerConfigMissingGPSName(t *testing.T) {
	conf := registry.Config{}

	_, err := ParseLoggerConfig(conf)
	if err == nil {
		t.Fatal("expected error for missing gps_name")
	}
}

func TestLoggerConfigEmptyGPSName(t *testing.T) {
	conf := registry.Config{
		"attributes": map[string]any{
			"gps_name": "",
		},
	}

	_, err := ParseLoggerConfig(conf)
	if err == nil {
		t.Fatal("expected error for empty gps_name")
	}
}
