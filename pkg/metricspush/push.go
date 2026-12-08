// Package metricspush starts a single background push of all registered
// VictoriaMetrics metrics to a VictoriaMetrics instance, shared across the GPS
// component and logger service.
//
// Metrics push is process-global, so Init starts the pusher at most once per
// process regardless of how many gorai components call it. The GPS stack has
// no main of its own -- it is loaded into a gorai robot binary -- so each
// component initializes push from its own config and the first non-empty URL
// wins.
package metricspush

import (
	"sync"
	"time"

	"github.com/VictoriaMetrics/metrics"
)

const defaultInterval = 10 * time.Second

var once sync.Once

// Config holds VictoriaMetrics push settings parsed from component attributes.
type Config struct {
	URL      string
	Interval time.Duration
	Labels   string
}

// ParseAttrs extracts push settings from a gorai component attribute map.
// Recognized keys: victoria_metrics_url (string),
// victoria_metrics_push_seconds (number), victoria_metrics_labels (string).
// An absent or non-positive interval defaults to 10s.
func ParseAttrs(attrs map[string]any) Config {
	c := Config{Interval: defaultInterval}
	if v, ok := attrs["victoria_metrics_url"].(string); ok {
		c.URL = v
	}
	if v, ok := attrs["victoria_metrics_labels"].(string); ok {
		c.Labels = v
	}
	switch v := attrs["victoria_metrics_push_seconds"].(type) {
	case float64:
		if v > 0 {
			c.Interval = time.Duration(v) * time.Second
		}
	case int:
		if v > 0 {
			c.Interval = time.Duration(v) * time.Second
		}
	case int64:
		if v > 0 {
			c.Interval = time.Duration(v) * time.Second
		}
	}
	return c
}

// Init begins pushing all registered metrics to url on the given interval, at
// most once per process. An empty url disables push; a non-positive interval
// defaults to 10s. extraLabels is Prometheus label syntax without braces, e.g.
// instance="gps".
func Init(url string, interval time.Duration, extraLabels string) error {
	if url == "" {
		return nil
	}
	if interval <= 0 {
		interval = defaultInterval
	}
	var err error
	once.Do(func() {
		err = metrics.InitPush(url, interval, extraLabels, true)
	})
	return err
}
