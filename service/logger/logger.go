// Package logger implements a gorai GPS logger service that subscribes
// to GPS NMEA subjects on NATS and logs received sentences.
package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VictoriaMetrics/metrics"
	gpspkg "github.com/emergingrobotics/gorai-gps/pkg/gps"
	"github.com/emergingrobotics/gorai-gps/pkg/metricspush"
	"github.com/emergingrobotics/gorai/pkg/registry"
	"github.com/emergingrobotics/gorai/pkg/resource"
	"github.com/emergingrobotics/gorai/pkg/subjects"
	"github.com/nats-io/nats.go"
)

func init() {
	registry.RegisterService("gps", "logger", New)
}

const maxGPSMessageSize = 4096

var (
	messagesReceived = metrics.NewCounter("gorai_gps_logger_messages_received_total")
	loggerErrors     = metrics.NewCounter("gorai_gps_logger_errors_total")

	validSubjectSegment = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

var sentenceDescriptions = map[string]string{
	"GGA": "Fix Quality Data (position, altitude, satellites)",
	"RMC": "Recommended Minimum (position, speed, date/time)",
	"GSA": "Satellite Status (active satellites, DOP)",
	"GSV": "Satellites in View",
	"VTG": "Course Over Ground (track, speed)",
	"GLL": "Geographic Position (lat/lon, time)",
	"GNS": "GNSS Fix Data",
	"ZDA": "Date and Time",
}

// Service is the gorai GPS logger service.
type Service struct {
	name      resource.Name
	config    *LoggerConfig
	logger    *slog.Logger
	natsConn  *nats.Conn
	subject   string
	startTime time.Time

	messageCount atomic.Uint64
	errorCount   atomic.Uint64

	mu           sync.RWMutex
	subscription *nats.Subscription
	wg           sync.WaitGroup
	stopOnce     sync.Once
	stopCh       chan struct{}
	running      bool
}

// New creates a new GPS logger service instance.
func New(ctx context.Context, deps registry.Dependencies, conf registry.Config) (any, error) {
	cfg, err := ParseLoggerConfig(conf)
	if err != nil {
		return nil, fmt.Errorf("parsing logger config: %w", err)
	}

	instanceName := "gps-logger"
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
	if !validSubjectSegment.MatchString(cfg.GPSName) {
		return nil, fmt.Errorf("invalid gps_name %q: must match [a-zA-Z0-9_-]+", cfg.GPSName)
	}

	logger := slog.Default()
	if deps != nil {
		if l, err := deps.Get("logger"); err == nil {
			if sl, ok := l.(*slog.Logger); ok {
				logger = sl
			}
		}
	}
	logger = logger.With("service", "gps-logger", "name", instanceName)

	var natsConn *nats.Conn
	if deps != nil {
		if nc, err := deps.Get("nats"); err == nil {
			if conn, ok := nc.(*nats.Conn); ok {
				natsConn = conn
			}
		}
	}
	if natsConn == nil {
		logger.Warn("NATS connection not available, GPS messages will not be received")
	}

	sb := subjects.NewBuilder(namespace)
	subject := sb.ComponentData(cfg.GPSName)

	return &Service{
		name:     resource.NewServiceName("gorai", "gps", instanceName),
		config:   cfg,
		logger:   logger,
		natsConn: natsConn,
		subject:  subject,
		stopCh:   make(chan struct{}),
	}, nil
}

// Name returns the resource name.
func (s *Service) Name() resource.Name {
	return s.name
}

// Start begins listening for GPS messages.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	s.running = true
	s.startTime = time.Now()
	s.mu.Unlock()

	s.logger.Info("starting GPS logger", "subject", s.subject, "verbose", s.config.Verbose)

	if err := metricspush.Init(s.config.VM.URL, s.config.VM.Interval, s.config.VM.Labels); err != nil {
		s.logger.Error("failed to start metrics push", "error", err)
	} else if s.config.VM.URL != "" {
		s.logger.Info("metrics push started", "url", s.config.VM.URL, "interval", s.config.VM.Interval)
	}

	if s.natsConn != nil {
		sub, err := s.natsConn.Subscribe(s.subject, s.handleMessage)
		if err != nil {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
			return fmt.Errorf("subscribing to %s: %w", s.subject, err)
		}
		s.mu.Lock()
		s.subscription = sub
		s.mu.Unlock()
	}

	s.wg.Add(1)
	go s.runDone(ctx)

	return nil
}

func (s *Service) runDone(ctx context.Context) {
	defer s.wg.Done()
	select {
	case <-ctx.Done():
	case <-s.stopCh:
	}
}

func (s *Service) handleMessage(msg *nats.Msg) {
	if len(msg.Data) > maxGPSMessageSize {
		s.logger.Error("GPS message too large", "data_size", len(msg.Data))
		s.errorCount.Add(1)
		loggerErrors.Inc()
		return
	}

	var gpsMsg gpspkg.GPSMessage
	if err := json.Unmarshal(msg.Data, &gpsMsg); err != nil {
		s.logger.Error("unmarshaling GPS message", "error", err, "data_size", len(msg.Data))
		s.errorCount.Add(1)
		loggerErrors.Inc()
		return
	}

	s.messageCount.Add(1)
	messagesReceived.Inc()

	s.logger.Info("GPS sentence",
		"timestamp", gpsMsg.Timestamp.Format(time.RFC3339),
		"source", gpsMsg.Source,
		"sentence", gpsMsg.Sentence,
	)

	if s.config.Verbose && len(gpsMsg.Sentence) >= 6 {
		sentenceType := gpsMsg.Sentence[3:6]
		if idx := strings.Index(sentenceType, ","); idx >= 0 {
			sentenceType = sentenceType[:idx]
		}
		if desc, ok := sentenceDescriptions[sentenceType]; ok {
			s.logger.Info("sentence type", "type", sentenceType, "description", desc)
		}
	}
}

// Reconfigure updates the service configuration.
func (s *Service) Reconfigure(_ context.Context, _ resource.Dependencies, conf resource.Config) error {
	regConf := registry.Config(conf.Attributes)
	cfg, err := ParseLoggerConfig(regConf)
	if err != nil {
		return fmt.Errorf("parsing logger config: %w", err)
	}

	s.mu.Lock()
	s.config = cfg
	s.mu.Unlock()

	s.logger.Info("reconfigured", "gps_name", cfg.GPSName, "verbose", cfg.Verbose)
	return nil
}

// DoCommand handles extensibility commands.
func (s *Service) DoCommand(_ context.Context, cmd map[string]any) (map[string]any, error) {
	command, ok := cmd["command"].(string)
	if !ok {
		return nil, fmt.Errorf("missing 'command' field")
	}

	switch command {
	case "ping":
		return map[string]any{"response": "pong"}, nil

	case "status":
		s.mu.RLock()
		running := s.running
		s.mu.RUnlock()
		return map[string]any{
			"running":           running,
			"messages_received": s.messageCount.Load(),
			"errors":            s.errorCount.Load(),
		}, nil

	default:
		return nil, fmt.Errorf("unknown command: %s", command)
	}
}

// Close stops the service gracefully.
func (s *Service) Close(ctx context.Context) error {
	s.logger.Info("closing GPS logger")

	s.stopOnce.Do(func() {
		close(s.stopCh)
	})

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		s.logger.Warn("timeout waiting for GPS logger shutdown")
	case <-ctx.Done():
		return ctx.Err()
	}

	s.mu.Lock()
	if s.subscription != nil {
		if err := s.subscription.Unsubscribe(); err != nil {
			s.logger.Error("unsubscribing", "error", err)
		}
		s.subscription = nil
	}
	s.running = false
	s.mu.Unlock()

	s.logger.Info("GPS logger closed",
		"total_received", s.messageCount.Load(),
		"total_errors", s.errorCount.Load(),
	)
	return nil
}
