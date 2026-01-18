package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
)

// Config holds the GPS logger configuration
type Config struct {
	// NATS configuration
	NATSURL    string
	Namespace  string
	RobotName  string
	MaxRetries int

	// Logging options
	Verbose bool

	// Optional custom logger
	Logger *log.Logger

	// Optional message handler (if nil, logs to Logger)
	MessageHandler func(msg GPSMessage)
}

// GPSMessage represents a single NMEA sentence with metadata
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

// Logger subscribes to GPS NMEA data from NATS and logs it
type Logger struct {
	config *Config
	nc     *nats.Conn
	logger *log.Logger

	// Statistics
	messageCount int64
	errorCount   int64
}

// New creates a new GPS logger
func New(config *Config) (*Logger, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Set defaults
	if config.NATSURL == "" {
		config.NATSURL = "nats://localhost:4222"
	}
	if config.Namespace == "" {
		config.Namespace = "gorai"
	}
	if config.RobotName == "" {
		config.RobotName = "robot"
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 30
	}

	logger := config.Logger
	if logger == nil {
		logger = log.Default()
	}

	return &Logger{
		config: config,
		logger: logger,
	}, nil
}

// Start starts the GPS logger
// This method blocks until ctx is cancelled
func (l *Logger) Start(ctx context.Context) error {
	// Connect to NATS
	var err error
	l.nc, err = l.connectNATS(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to NATS: %w", err)
	}
	defer l.nc.Close()

	l.logger.Printf("Connected to NATS at %s", l.config.NATSURL)

	// Determine topic
	topic := fmt.Sprintf("%s.%s.gps.nmea", l.config.Namespace, l.config.RobotName)
	l.logger.Printf("Subscribing to topic: %s", topic)

	// Subscribe
	sub, err := l.nc.Subscribe(topic, l.handleMessage)
	if err != nil {
		return fmt.Errorf("failed to subscribe: %w", err)
	}
	defer sub.Unsubscribe()

	l.logger.Println("GPS Logger running...")

	// Wait for context cancellation
	<-ctx.Done()

	finalCount := atomic.LoadInt64(&l.messageCount)
	finalErrors := atomic.LoadInt64(&l.errorCount)
	l.logger.Printf("Shutting down... Processed %d messages (%d errors)", finalCount, finalErrors)

	return nil
}

// GetStatistics returns current statistics
func (l *Logger) GetStatistics() (messageCount, errorCount int64) {
	return atomic.LoadInt64(&l.messageCount), atomic.LoadInt64(&l.errorCount)
}

// connectNATS connects to NATS with retry logic
func (l *Logger) connectNATS(ctx context.Context) (*nats.Conn, error) {
	var nc *nats.Conn
	var err error

	for i := 0; i < l.config.MaxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		nc, err = nats.Connect(l.config.NATSURL,
			nats.MaxReconnects(-1),
			nats.ReconnectWait(2*time.Second),
			nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
				if err != nil {
					l.logger.Printf("NATS disconnected: %v", err)
				}
			}),
			nats.ReconnectHandler(func(nc *nats.Conn) {
				l.logger.Printf("NATS reconnected to %s", nc.ConnectedUrl())
			}),
		)

		if err == nil {
			return nc, nil
		}

		l.logger.Printf("NATS connection attempt %d/%d failed: %v", i+1, l.config.MaxRetries, err)

		if i < l.config.MaxRetries-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}

	return nil, fmt.Errorf("exhausted %d retry attempts: %w", l.config.MaxRetries, err)
}

// handleMessage handles a GPS message
func (l *Logger) handleMessage(m *nats.Msg) {
	var msg GPSMessage
	if err := json.Unmarshal(m.Data, &msg); err != nil {
		atomic.AddInt64(&l.errorCount, 1)
		l.logger.Printf("Error unmarshaling message: %v", err)
		return
	}

	count := atomic.AddInt64(&l.messageCount, 1)

	// Use custom handler if provided
	if l.config.MessageHandler != nil {
		l.config.MessageHandler(msg)
	} else {
		// Default: log to logger
		l.logger.Printf("[%s] %s (source: %s)",
			msg.Timestamp.Format(time.RFC3339),
			msg.Sentence,
			msg.Source)

		// In verbose mode, identify sentence type
		if l.config.Verbose && len(msg.Sentence) >= 6 {
			sentenceType := msg.Sentence[3:6]
			description := describeSentenceType(sentenceType)
			if description != "" {
				l.logger.Printf("  → %s", description)
			}
		}
	}

	// Log stats every 100 messages
	if count%100 == 0 {
		errors := atomic.LoadInt64(&l.errorCount)
		l.logger.Printf("Stats: %d messages received (%d errors)", count, errors)
	}
}

func describeSentenceType(sentenceType string) string {
	descriptions := map[string]string{
		"GGA": "Fix Quality Data (position, altitude, satellites)",
		"RMC": "Recommended Minimum Data (position, speed, date/time)",
		"GSA": "Satellite Status (active satellites, DOP)",
		"GSV": "Satellites in View (satellite info)",
		"VTG": "Course Over Ground (track, speed)",
		"GLL": "Geographic Position (lat/lon, time)",
		"GNS": "GNSS Fix Data (combined GPS/GLONASS)",
		"ZDA": "Date and Time",
	}

	return descriptions[sentenceType]
}
