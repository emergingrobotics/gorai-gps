package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
)

const (
	defaultNATSURL   = "nats://localhost:4222"
	defaultNamespace = "gorai"
	defaultRobotName = "robot"
)

// Config holds the application configuration
type Config struct {
	NATSURL    string
	Namespace  string
	RobotName  string
	MaxRetries int
	Verbose    bool
}

// GPSMessage represents a single NMEA sentence with metadata
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

func main() {
	// Parse command-line flags
	cfg := parseFlags()

	// Setup context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("Received signal %v, shutting down...", sig)
		cancel()
	}()

	// Run the logger
	if err := run(ctx, cfg); err != nil {
		log.Fatalf("Error: %v", err)
	}

	log.Println("GPS Logger stopped")
}

func parseFlags() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.NATSURL, "nats-url", getEnv("NATS_URL", defaultNATSURL), "NATS server URL")
	flag.StringVar(&cfg.Namespace, "namespace", getEnv("GORAI_NAMESPACE", defaultNamespace), "NATS topic namespace")
	flag.StringVar(&cfg.RobotName, "robot-name", getEnv("GORAI_ROBOT_NAME", defaultRobotName), "Robot name")
	flag.IntVar(&cfg.MaxRetries, "max-retries", 30, "Maximum connection retry attempts")
	flag.BoolVar(&cfg.Verbose, "verbose", false, "Enable verbose logging")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "GPS Logger - Subscribes to GPS NMEA messages from NATS and logs them\n\n")
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nEnvironment variables:\n")
		fmt.Fprintf(os.Stderr, "  NATS_URL         - NATS server URL (default: %s)\n", defaultNATSURL)
		fmt.Fprintf(os.Stderr, "  GORAI_NAMESPACE  - Topic namespace (default: %s)\n", defaultNamespace)
		fmt.Fprintf(os.Stderr, "  GORAI_ROBOT_NAME - Robot name (default: %s)\n", defaultRobotName)
	}

	flag.Parse()
	return cfg
}

func run(ctx context.Context, cfg *Config) error {
	log.Printf("Starting GPS Logger...")
	log.Printf("  NATS URL: %s", cfg.NATSURL)
	log.Printf("  Namespace: %s", cfg.Namespace)
	log.Printf("  Robot Name: %s", cfg.RobotName)
	log.Printf("  Verbose: %v", cfg.Verbose)

	// Connect to NATS
	nc, err := connectNATS(ctx, cfg.NATSURL, cfg.MaxRetries)
	if err != nil {
		return fmt.Errorf("failed to connect to NATS: %w", err)
	}
	defer nc.Close()

	log.Println("Connected to NATS successfully")

	// Construct topic
	topic := fmt.Sprintf("%s.%s.gps.nmea", cfg.Namespace, cfg.RobotName)
	log.Printf("Subscribing to topic: %s", topic)

	// Subscribe and process messages
	return subscribeAndLog(ctx, nc, topic, cfg.Verbose)
}

func connectNATS(ctx context.Context, url string, maxRetries int) (*nats.Conn, error) {
	var nc *nats.Conn
	var err error

	for i := 0; i < maxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		nc, err = nats.Connect(url,
			nats.MaxReconnects(-1),
			nats.ReconnectWait(2*time.Second),
			nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
				if err != nil {
					log.Printf("NATS disconnected: %v", err)
				}
			}),
			nats.ReconnectHandler(func(nc *nats.Conn) {
				log.Printf("NATS reconnected to %s", nc.ConnectedUrl())
			}),
		)

		if err == nil {
			return nc, nil
		}

		log.Printf("NATS connection attempt %d/%d failed: %v", i+1, maxRetries, err)

		if i < maxRetries-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}

	return nil, fmt.Errorf("exhausted %d retry attempts: %w", maxRetries, err)
}

func subscribeAndLog(ctx context.Context, nc *nats.Conn, topic string, verbose bool) error {
	var messageCount int64
	var errorCount int64

	// Create subscription
	sub, err := nc.Subscribe(topic, func(m *nats.Msg) {
		var msg GPSMessage
		if err := json.Unmarshal(m.Data, &msg); err != nil {
			atomic.AddInt64(&errorCount, 1)
			log.Printf("Error unmarshaling message: %v", err)
			return
		}

		count := atomic.AddInt64(&messageCount, 1)

		// Log GPS sentence
		log.Printf("[%s] %s (source: %s)",
			msg.Timestamp.Format(time.RFC3339),
			msg.Sentence,
			msg.Source)

		// In verbose mode, identify sentence type
		if verbose && len(msg.Sentence) >= 6 {
			sentenceType := msg.Sentence[3:6]
			description := describeSentenceType(sentenceType)
			if description != "" {
				log.Printf("  → %s", description)
			}
		}

		// Log stats every 100 messages
		if count%100 == 0 {
			errors := atomic.LoadInt64(&errorCount)
			log.Printf("Stats: %d messages received (%d errors)", count, errors)
		}
	})

	if err != nil {
		return fmt.Errorf("failed to subscribe: %w", err)
	}
	defer sub.Unsubscribe()

	log.Println("GPS Logger running (Ctrl+C to stop)...")

	// Wait for context cancellation
	<-ctx.Done()

	finalCount := atomic.LoadInt64(&messageCount)
	finalErrors := atomic.LoadInt64(&errorCount)
	log.Printf("Shutting down... Processed %d messages (%d errors)", finalCount, finalErrors)

	return nil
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

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
