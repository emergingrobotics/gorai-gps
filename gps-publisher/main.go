package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"go.bug.st/serial"
)

const (
	defaultNATSURL   = "nats://localhost:4222"
	defaultDevice    = "/dev/ttyUSB0"
	defaultBaudRate  = 9600
	defaultNamespace = "gorai"
	defaultRobotName = "robot"
)

// Config holds the application configuration
type Config struct {
	NATSURL    string
	Device     string
	BaudRate   int
	Namespace  string
	RobotName  string
	MaxRetries int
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

	// Run the publisher
	if err := run(ctx, cfg); err != nil {
		log.Fatalf("Error: %v", err)
	}

	log.Println("GPS Publisher stopped")
}

func parseFlags() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.NATSURL, "nats-url", getEnv("NATS_URL", defaultNATSURL), "NATS server URL")
	flag.StringVar(&cfg.Device, "device", getEnv("GPS_DEVICE", defaultDevice), "Serial device path")
	flag.IntVar(&cfg.BaudRate, "baud-rate", getEnvInt("GPS_BAUD_RATE", defaultBaudRate), "Serial baud rate")
	flag.StringVar(&cfg.Namespace, "namespace", getEnv("GORAI_NAMESPACE", defaultNamespace), "NATS topic namespace")
	flag.StringVar(&cfg.RobotName, "robot-name", getEnv("GORAI_ROBOT_NAME", defaultRobotName), "Robot name")
	flag.IntVar(&cfg.MaxRetries, "max-retries", 30, "Maximum connection retry attempts")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "GPS Publisher - Reads NMEA data from serial port and publishes to NATS\n\n")
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nEnvironment variables:\n")
		fmt.Fprintf(os.Stderr, "  NATS_URL         - NATS server URL (default: %s)\n", defaultNATSURL)
		fmt.Fprintf(os.Stderr, "  GPS_DEVICE       - Serial device path (default: %s)\n", defaultDevice)
		fmt.Fprintf(os.Stderr, "  GPS_BAUD_RATE    - Serial baud rate (default: %d)\n", defaultBaudRate)
		fmt.Fprintf(os.Stderr, "  GORAI_NAMESPACE  - Topic namespace (default: %s)\n", defaultNamespace)
		fmt.Fprintf(os.Stderr, "  GORAI_ROBOT_NAME - Robot name (default: %s)\n", defaultRobotName)
	}

	flag.Parse()
	return cfg
}

func run(ctx context.Context, cfg *Config) error {
	log.Printf("Starting GPS Publisher...")
	log.Printf("  NATS URL: %s", cfg.NATSURL)
	log.Printf("  Serial Device: %s", cfg.Device)
	log.Printf("  Baud Rate: %d", cfg.BaudRate)
	log.Printf("  Namespace: %s", cfg.Namespace)
	log.Printf("  Robot Name: %s", cfg.RobotName)

	// Connect to NATS
	nc, err := connectNATS(ctx, cfg.NATSURL, cfg.MaxRetries)
	if err != nil {
		return fmt.Errorf("failed to connect to NATS: %w", err)
	}
	defer nc.Close()

	log.Println("Connected to NATS successfully")

	// Construct topic
	topic := fmt.Sprintf("%s.%s.gps.nmea", cfg.Namespace, cfg.RobotName)
	log.Printf("Publishing to topic: %s", topic)

	// Check if we should use the simulator
	if cfg.Device == "/dev/gps-sim" {
		log.Println("Using GPS simulator (device: /dev/gps-sim)")
		log.Println("Simulation: Starting at Golden Gate Bridge, moving east at 60 mph")
		log.Println("Start time: 2026-01-01 00:00:00 UTC")
		return runSimulator(ctx, nc, topic, cfg.Device)
	}

	// Open real serial port
	port, err := openSerialPort(ctx, cfg.Device, cfg.BaudRate, cfg.MaxRetries)
	if err != nil {
		return fmt.Errorf("failed to open serial port: %w", err)
	}
	defer port.Close()

	log.Printf("Opened serial port %s successfully", cfg.Device)

	// Read and publish GPS data from real device
	return readAndPublishGPS(ctx, port, nc, topic, cfg.Device)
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

func openSerialPort(ctx context.Context, device string, baudRate, maxRetries int) (serial.Port, error) {
	mode := &serial.Mode{
		BaudRate: baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	var port serial.Port
	var err error

	for i := 0; i < maxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		port, err = serial.Open(device, mode)
		if err == nil {
			return port, nil
		}

		log.Printf("Serial port open attempt %d/%d failed: %v", i+1, maxRetries, err)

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

func readAndPublishGPS(ctx context.Context, port serial.Port, nc *nats.Conn, topic, deviceName string) error {
	scanner := bufio.NewScanner(port)
	lineCount := 0
	errorCount := 0
	lastLogTime := time.Now()

	log.Println("GPS Publisher running (Ctrl+C to stop)...")

	for {
		select {
		case <-ctx.Done():
			log.Printf("Shutting down... Published %d sentences (%d errors)", lineCount, errorCount)
			return nil
		default:
		}

		// Scan with timeout
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("error reading from serial port: %w", err)
			}
			// EOF reached
			return nil
		}

		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines
		if line == "" {
			continue
		}

		// Basic NMEA validation - must start with $ or !
		if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "!") {
			log.Printf("Skipping non-NMEA line: %s", line)
			continue
		}

		lineCount++

		// Create message
		msg := GPSMessage{
			Sentence:  line,
			Timestamp: time.Now().UTC(),
			Source:    deviceName,
		}

		// Marshal to JSON
		data, err := json.Marshal(msg)
		if err != nil {
			log.Printf("Error marshaling message: %v", err)
			errorCount++
			continue
		}

		// Publish to NATS
		if err := nc.Publish(topic, data); err != nil {
			log.Printf("Error publishing message: %v", err)
			errorCount++
			continue
		}

		// Log progress every 100 sentences or every 10 seconds
		if lineCount%100 == 0 || time.Since(lastLogTime) > 10*time.Second {
			log.Printf("Published %d GPS sentences (errors: %d)", lineCount, errorCount)
			lastLogTime = time.Now()
		}
	}
}

func runSimulator(ctx context.Context, nc *nats.Conn, topic, deviceName string) error {
	// Create simulator
	sim := NewSimulator()
	scanner := sim.Scanner(ctx)

	lineCount := 0
	errorCount := 0
	lastLogTime := time.Now()

	log.Println("GPS Simulator running (Ctrl+C to stop)...")

	for {
		select {
		case <-ctx.Done():
			log.Printf("Shutting down... Published %d sentences (%d errors)", lineCount, errorCount)
			return nil
		default:
		}

		// Scan for next line
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("error reading from simulator: %w", err)
			}
			// EOF reached
			return nil
		}

		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines
		if line == "" {
			continue
		}

		// Basic NMEA validation - must start with $ or !
		if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "!") {
			log.Printf("Skipping non-NMEA line: %s", line)
			continue
		}

		lineCount++

		// Create message
		msg := GPSMessage{
			Sentence:  line,
			Timestamp: time.Now().UTC(),
			Source:    deviceName,
		}

		// Marshal to JSON
		data, err := json.Marshal(msg)
		if err != nil {
			log.Printf("Error marshaling message: %v", err)
			errorCount++
			continue
		}

		// Publish to NATS
		if err := nc.Publish(topic, data); err != nil {
			log.Printf("Error publishing message: %v", err)
			errorCount++
			continue
		}

		// Log progress every 50 sentences or every 10 seconds
		if lineCount%50 == 0 || time.Since(lastLogTime) > 10*time.Second {
			log.Printf("Published %d GPS sentences (errors: %d)", lineCount, errorCount)
			lastLogTime = time.Now()
		}
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if result, err := strconv.Atoi(value); err == nil {
			return result
		}
		log.Printf("Warning: invalid integer value for %s: %s, using default %d", key, value, defaultValue)
	}
	return defaultValue
}
