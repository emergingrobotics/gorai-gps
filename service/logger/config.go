package logger

import (
	"fmt"

	"github.com/emergingrobotics/gorai-gps/pkg/metricspush"
	"github.com/emergingrobotics/gorai/pkg/registry"
)

// LoggerConfig holds GPS logger service configuration.
type LoggerConfig struct {
	GPSName string
	Verbose bool
	VM      metricspush.Config
}

// ParseLoggerConfig parses a LoggerConfig from registry.Config.
func ParseLoggerConfig(conf registry.Config) (*LoggerConfig, error) {
	cfg := &LoggerConfig{}

	attrs := conf
	if nested, ok := conf["attributes"].(map[string]any); ok {
		attrs = nested
	}

	if val, ok := attrs["gps_name"].(string); ok {
		cfg.GPSName = val
	}

	if val, ok := attrs["verbose"].(bool); ok {
		cfg.Verbose = val
	}

	cfg.VM = metricspush.ParseAttrs(attrs)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate checks that the configuration has all required fields.
func (c *LoggerConfig) Validate() error {
	if c.GPSName == "" {
		return fmt.Errorf("gps_name is required")
	}
	return nil
}
