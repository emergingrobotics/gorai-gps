package nmea

import (
	"fmt"

	"github.com/emergingrobotics/gorai-gps/pkg/metricspush"
	"github.com/emergingrobotics/gorai/pkg/registry"
)

const (
	defaultDevice     = "/dev/gps-sim"
	defaultBaudRate   = 9600
	defaultMaxRetries = 30
)

// GPSConfig holds GPS component configuration.
type GPSConfig struct {
	Device     string
	BaudRate   int
	MaxRetries int
	VM         metricspush.Config
}

// ParseGPSConfig parses a GPSConfig from registry.Config.
func ParseGPSConfig(conf registry.Config) (*GPSConfig, error) {
	cfg := &GPSConfig{
		Device:     defaultDevice,
		BaudRate:   defaultBaudRate,
		MaxRetries: defaultMaxRetries,
	}

	// The framework merges attributes flat into conf, but RDL JSON
	// nests them under "attributes". Check both locations.
	attrs := conf
	if nested, ok := conf["attributes"].(map[string]any); ok {
		attrs = nested
	}

	if val, ok := attrs["device"].(string); ok && val != "" {
		cfg.Device = val
	}

	if val, ok := attrs["baud_rate"]; ok {
		switch v := val.(type) {
		case float64:
			cfg.BaudRate = int(v)
		case int:
			cfg.BaudRate = v
		case int64:
			cfg.BaudRate = int(v)
		default:
			return nil, fmt.Errorf("baud_rate: expected number, got %T", val)
		}
	}

	if val, ok := attrs["max_retries"]; ok {
		switch v := val.(type) {
		case float64:
			cfg.MaxRetries = int(v)
		case int:
			cfg.MaxRetries = v
		case int64:
			cfg.MaxRetries = int(v)
		default:
			return nil, fmt.Errorf("max_retries: expected number, got %T", val)
		}
	}

	cfg.VM = metricspush.ParseAttrs(attrs)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks that the configuration values are valid.
func (c *GPSConfig) Validate() error {
	if c.Device == "" {
		return fmt.Errorf("device must be non-empty")
	}
	if c.BaudRate <= 0 {
		return fmt.Errorf("baud_rate must be > 0, got %d", c.BaudRate)
	}
	if c.MaxRetries < 1 {
		return fmt.Errorf("max_retries must be >= 1, got %d", c.MaxRetries)
	}
	return nil
}
