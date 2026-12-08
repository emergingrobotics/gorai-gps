// Package nmea implements a gorai GPS component that reads NMEA 0183
// sentences from a serial port or built-in simulator, publishes them
// to NATS, and implements the sensor.GPS interface.
package nmea

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VictoriaMetrics/metrics"
	gpspkg "github.com/emergingrobotics/gorai-gps/pkg/gps"
	"github.com/emergingrobotics/gorai-gps/pkg/metricspush"
	"github.com/emergingrobotics/gorai/components/sensor"
	"github.com/emergingrobotics/gorai/pkg/registry"
	"github.com/emergingrobotics/gorai/pkg/resource"
	"github.com/emergingrobotics/gorai/pkg/subjects"
	"github.com/nats-io/nats.go"
	"go.bug.st/serial"
)

func init() {
	registry.RegisterComponent("gps", "nmea", New)
}

var (
	sentencesPublished = metrics.NewCounter("gorai_gps_sentences_published_total")
	publishErrors      = metrics.NewCounter("gorai_gps_publish_errors_total")

	// gpsUptimeBits holds the gorai_gps_uptime_seconds gauge value as float64
	// bits; the registered gauge callback reads it at collection time.
	gpsUptimeBits atomic.Uint64

	validSubjectSegment = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

func init() {
	metrics.NewGauge("gorai_gps_uptime_seconds", func() float64 {
		return math.Float64frombits(gpsUptimeBits.Load())
	})
}

// GPS is the gorai GPS NMEA component.
type GPS struct {
	name      resource.Name
	config    *GPSConfig
	logger    *slog.Logger
	natsConn  *nats.Conn
	subject   string
	startTime time.Time

	// Parsed GPS state
	stateMu    sync.RWMutex
	latitude   float64
	longitude  float64
	altitude   float64
	heading    float64
	speedKnots float64
	fixQuality int
	satellites int
	hdop       float64
	valid      bool

	// Statistics
	lineCount  atomic.Int64
	errorCount atomic.Int64

	mu       sync.RWMutex
	wg       sync.WaitGroup
	stopOnce sync.Once
	stopCh   chan struct{}
	cancel   context.CancelFunc
	running  bool
}

// New creates a new GPS NMEA component.
func New(ctx context.Context, deps registry.Dependencies, conf registry.Config) (any, error) {
	cfg, err := ParseGPSConfig(conf)
	if err != nil {
		return nil, fmt.Errorf("parsing GPS config: %w", err)
	}

	instanceName := "gps"
	if n, ok := conf["name"].(string); ok && n != "" {
		instanceName = n
	}

	namespace := "gorai"
	if ns, ok := conf["namespace"].(string); ok && ns != "" {
		namespace = ns
	}
	if rn, ok := conf["robot_name"].(string); ok && rn != "" {
		namespace = rn
	}
	if rid, ok := conf["robot_id"].(string); ok && rid != "" {
		namespace = rid
	}

	if !validSubjectSegment.MatchString(namespace) {
		return nil, fmt.Errorf("invalid namespace %q: must match [a-zA-Z0-9_-]+", namespace)
	}
	if !validSubjectSegment.MatchString(instanceName) {
		return nil, fmt.Errorf("invalid name %q: must match [a-zA-Z0-9_-]+", instanceName)
	}

	logger := slog.Default()
	if deps != nil {
		if l, err := deps.Get("logger"); err == nil {
			if sl, ok := l.(*slog.Logger); ok {
				logger = sl
			}
		}
	}
	logger = logger.With("component", "gps-nmea", "name", instanceName)

	var natsConn *nats.Conn
	if deps != nil {
		if nc, err := deps.Get("nats"); err == nil {
			if conn, ok := nc.(*nats.Conn); ok {
				natsConn = conn
			}
		}
	}
	if natsConn == nil {
		logger.Warn("NATS connection not available, sentences will not be published")
	}

	sb := subjects.NewBuilder(namespace)
	subject := sb.ComponentData(instanceName)

	return &GPS{
		name:     resource.NewComponentName("gorai", "gps", instanceName),
		config:   cfg,
		logger:   logger,
		natsConn: natsConn,
		subject:  subject,
		stopCh:   make(chan struct{}),
	}, nil
}

// Name returns the resource name.
func (g *GPS) Name() resource.Name {
	return g.name
}

// Start begins reading NMEA sentences and publishing to NATS.
func (g *GPS) Start(ctx context.Context) error {
	g.mu.Lock()
	g.running = true
	g.startTime = time.Now()
	g.mu.Unlock()

	g.logger.Info("starting GPS component",
		"subject", g.subject,
		"device", g.config.Device,
		"simulator", g.config.Device == "/dev/gps-sim",
	)

	if err := metricspush.Init(g.config.VM.URL, g.config.VM.Interval, g.config.VM.Labels); err != nil {
		g.logger.Error("failed to start metrics push", "error", err)
	} else if g.config.VM.URL != "" {
		g.logger.Info("metrics push started", "url", g.config.VM.URL, "interval", g.config.VM.Interval)
	}

	readCtx, cancel := context.WithCancel(ctx)
	g.cancel = cancel

	if g.config.Device == "/dev/gps-sim" {
		g.logger.Info("using GPS simulator (device: /dev/gps-sim)")
		g.wg.Add(2)
		go func() {
			defer g.wg.Done()
			sim := NewSimulator()
			scanner := sim.Scanner(readCtx)
			g.readAndPublish(readCtx, scanner, "/dev/gps-sim")
		}()
	} else {
		// Open serial port synchronously so Start() returns the error
		port, err := g.openSerialPort(readCtx)
		if err != nil {
			g.mu.Lock()
			g.running = false
			g.mu.Unlock()
			cancel()
			return fmt.Errorf("failed to open serial port: %w", err)
		}

		g.logger.Info("opened serial port", "device", g.config.Device)
		g.wg.Add(2)
		go func() {
			defer g.wg.Done()
			defer port.Close()
			g.readAndPublish(readCtx, bufio.NewScanner(port), g.config.Device)
		}()
	}

	go g.runUptime(readCtx)

	return nil
}

func (g *GPS) openSerialPort(ctx context.Context) (serial.Port, error) {
	mode := &serial.Mode{
		BaudRate: g.config.BaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	var port serial.Port
	var err error

	for i := 0; i < g.config.MaxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-g.stopCh:
			return nil, fmt.Errorf("stopped")
		default:
		}

		port, err = serial.Open(g.config.Device, mode)
		if err == nil {
			return port, nil
		}

		g.logger.Warn("serial port open retry", "attempt", i+1, "max", g.config.MaxRetries, "error", err)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-g.stopCh:
			return nil, fmt.Errorf("stopped")
		case <-time.After(2 * time.Second):
		}
	}

	return nil, fmt.Errorf("exhausted %d retry attempts: %w", g.config.MaxRetries, err)
}

func (g *GPS) readAndPublish(ctx context.Context, scanner *bufio.Scanner, deviceName string) {
	lastLogTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case <-g.stopCh:
			return
		default:
		}

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				g.logger.Error("scanner error", "error", err)
			}
			return
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "!") {
			continue
		}

		// Validate checksum before parsing
		if gpspkg.ValidateChecksum(line) {
			g.parseNMEA(line)
		} else {
			g.logger.Debug("skipping sentence with invalid checksum", "sentence", line)
		}

		// Publish to NATS (even with bad checksum -- raw sentence is still useful)
		msg := gpspkg.GPSMessage{
			Sentence:  line,
			Timestamp: time.Now().UTC(),
			Source:    deviceName,
		}

		data, err := json.Marshal(msg)
		if err != nil {
			g.logger.Error("marshaling GPS message", "error", err)
			g.errorCount.Add(1)
			publishErrors.Inc()
			continue
		}

		if g.natsConn != nil {
			if err := g.natsConn.Publish(g.subject, data); err != nil {
				g.logger.Error("publishing GPS sentence", "error", err)
				g.errorCount.Add(1)
				publishErrors.Inc()
				continue
			}
			sentencesPublished.Inc()
		}

		g.lineCount.Add(1)

		g.logger.Debug("sentence published", "sentence_type", getSentenceType(line))

		count := g.lineCount.Load()
		if count%100 == 0 || time.Since(lastLogTime) > 10*time.Second {
			g.logger.Info("GPS statistics", "published", count, "errors", g.errorCount.Load())
			lastLogTime = time.Now()
		}
	}
}

func (g *GPS) parseNMEA(sentence string) {
	// Determine sentence type from characters 3-6 (after $GP)
	if len(sentence) < 7 {
		return
	}

	sentenceType := getSentenceType(sentence)

	switch sentenceType {
	case "GGA":
		data, err := gpspkg.ParseGGA(sentence)
		if err != nil {
			g.logger.Debug("GGA parse error", "error", err)
			return
		}
		g.stateMu.Lock()
		g.latitude = data.Latitude
		g.longitude = data.Longitude
		g.altitude = data.Altitude
		g.fixQuality = data.FixQuality
		g.satellites = data.SatellitesUsed
		g.hdop = data.HDOP
		g.stateMu.Unlock()

	case "RMC":
		data, err := gpspkg.ParseRMC(sentence)
		if err != nil {
			g.logger.Debug("RMC parse error", "error", err)
			return
		}
		g.stateMu.Lock()
		g.latitude = data.Latitude
		g.longitude = data.Longitude
		g.speedKnots = data.SpeedKnots
		g.heading = data.Heading
		g.valid = data.Valid
		g.stateMu.Unlock()
	}
}

func getSentenceType(sentence string) string {
	if len(sentence) < 6 {
		return ""
	}
	// Skip $GP or $GN prefix, take 3-char type
	start := 3
	if strings.HasPrefix(sentence, "$GN") || strings.HasPrefix(sentence, "$GP") {
		start = 3
	}
	end := start + 3
	if end > len(sentence) {
		return ""
	}
	// Stop at comma
	sub := sentence[start:end]
	if idx := strings.Index(sub, ","); idx >= 0 {
		return sub[:idx]
	}
	return sub
}

func (g *GPS) runUptime(ctx context.Context) {
	defer g.wg.Done()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-g.stopCh:
			return
		case <-ticker.C:
			g.mu.RLock()
			elapsed := time.Since(g.startTime).Seconds()
			g.mu.RUnlock()
			gpsUptimeBits.Store(math.Float64bits(elapsed))
		}
	}
}

// Position returns latitude, longitude (degrees) and altitude (meters).
func (g *GPS) Position(_ context.Context) (lat, lng, alt float64, err error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	return g.latitude, g.longitude, g.altitude, nil
}

// LinearVelocity returns velocity in m/s (east, north, up).
func (g *GPS) LinearVelocity(_ context.Context) (x, y, z float64, err error) {
	g.stateMu.RLock()
	speed := g.speedKnots
	hdg := g.heading
	g.stateMu.RUnlock()

	east, north, up := gpspkg.SpeedToENU(speed, hdg)
	return east, north, up, nil
}

// Accuracy returns position accuracy in meters (horizontal, vertical).
func (g *GPS) Accuracy(_ context.Context) (horizontal, vertical float64, err error) {
	g.stateMu.RLock()
	hdop := g.hdop
	g.stateMu.RUnlock()

	if hdop == 0 {
		hdop = 99.9
	}
	return hdop * 5.0, hdop * 8.0, nil
}

// Fix returns the current fix type.
func (g *GPS) Fix(_ context.Context) (sensor.FixType, error) {
	g.stateMu.RLock()
	q := g.fixQuality
	g.stateMu.RUnlock()

	switch q {
	case 0:
		return sensor.FixNone, nil
	case 1:
		return sensor.FixGPS, nil
	case 2:
		return sensor.FixDGPS, nil
	default:
		return sensor.FixGPS, nil
	}
}

// GetHeading returns course over ground in degrees (0-360).
func (g *GPS) GetHeading(_ context.Context) (float64, error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	return g.heading, nil
}

// GetSatellitesUsed returns the number of satellites used in the fix.
func (g *GPS) GetSatellitesUsed(_ context.Context) (int, error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	return g.satellites, nil
}

// Readings returns all sensor readings as a map.
func (g *GPS) Readings(_ context.Context) (map[string]any, error) {
	g.stateMu.RLock()
	defer g.stateMu.RUnlock()
	return map[string]any{
		"latitude":            g.latitude,
		"longitude":           g.longitude,
		"altitude":            g.altitude,
		"heading":             g.heading,
		"speed_knots":         g.speedKnots,
		"fix":                 g.fixQuality,
		"satellites_used":     g.satellites,
		"horizontal_accuracy": g.hdop * 5.0,
		"vertical_accuracy":   g.hdop * 8.0,
	}, nil
}

// Reconfigure updates the configuration.
func (g *GPS) Reconfigure(_ context.Context, _ resource.Dependencies, conf resource.Config) error {
	regConf := registry.Config(conf.Attributes)
	cfg, err := ParseGPSConfig(regConf)
	if err != nil {
		return fmt.Errorf("parsing GPS config: %w", err)
	}

	g.mu.Lock()
	g.config = cfg
	g.mu.Unlock()

	g.logger.Info("reconfigured", "device", cfg.Device, "baud_rate", cfg.BaudRate)
	return nil
}

// DoCommand handles extensibility commands.
func (g *GPS) DoCommand(_ context.Context, cmd map[string]any) (map[string]any, error) {
	command, ok := cmd["command"].(string)
	if !ok {
		return nil, fmt.Errorf("missing 'command' field")
	}

	switch command {
	case "ping":
		return map[string]any{"response": "pong"}, nil

	case "status":
		g.mu.RLock()
		running := g.running
		device := g.config.Device
		g.mu.RUnlock()
		return map[string]any{
			"running":         running,
			"device":          device,
			"lines_published": g.lineCount.Load(),
			"errors":          g.errorCount.Load(),
		}, nil

	case "get_statistics":
		return map[string]any{
			"lines_published": g.lineCount.Load(),
			"errors":          g.errorCount.Load(),
		}, nil

	case "get_config":
		g.mu.RLock()
		device := g.config.Device
		baud := g.config.BaudRate
		g.mu.RUnlock()
		return map[string]any{
			"device":    device,
			"baud_rate": baud,
			"simulator": device == "/dev/gps-sim",
		}, nil

	default:
		return nil, fmt.Errorf("unknown command: %s", command)
	}
}

// Close stops the GPS component gracefully.
func (g *GPS) Close(ctx context.Context) error {
	g.logger.Info("closing GPS component")

	g.stopOnce.Do(func() {
		close(g.stopCh)
		if g.cancel != nil {
			g.cancel()
		}
	})

	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		g.logger.Warn("timeout waiting for GPS shutdown")
	case <-ctx.Done():
		return ctx.Err()
	}

	g.mu.Lock()
	g.running = false
	g.mu.Unlock()

	lines := g.lineCount.Load()
	errors := g.errorCount.Load()
	g.logger.Info("GPS component closed", "total_published", lines, "total_errors", errors)
	return nil
}

// Compile-time interface verification.
var _ sensor.GPS = (*GPS)(nil)
