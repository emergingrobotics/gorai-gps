package publisher

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"go.bug.st/serial"
)

// Config holds the GPS publisher configuration
type Config struct {
	// NATS configuration
	NATSURL    string
	Namespace  string
	RobotName  string
	MaxRetries int

	// Serial port configuration (ignored if using simulator)
	Device   string
	BaudRate int

	// Optional custom logger
	Logger *log.Logger
}

// GPSMessage represents a single NMEA sentence with metadata
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

// Publisher publishes GPS NMEA data to NATS
type Publisher struct {
	config *Config
	nc     *nats.Conn
	logger *log.Logger

	// Statistics
	lineCount  int64
	errorCount int64
}

// New creates a new GPS publisher
func New(config *Config) (*Publisher, error) {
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
	if config.Device == "" {
		config.Device = "/dev/ttyUSB0"
	}
	if config.BaudRate == 0 {
		config.BaudRate = 9600
	}

	logger := config.Logger
	if logger == nil {
		logger = log.Default()
	}

	return &Publisher{
		config: config,
		logger: logger,
	}, nil
}

// Start starts the GPS publisher
// This method blocks until ctx is cancelled
func (p *Publisher) Start(ctx context.Context) error {
	// Connect to NATS
	var err error
	p.nc, err = p.connectNATS(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to NATS: %w", err)
	}
	defer p.nc.Close()

	p.logger.Printf("Connected to NATS at %s", p.config.NATSURL)

	// Determine topic
	topic := fmt.Sprintf("%s.%s.gps.nmea", p.config.Namespace, p.config.RobotName)
	p.logger.Printf("Publishing to topic: %s", topic)

	// Check if we should use the simulator
	if p.config.Device == "/dev/gps-sim" {
		p.logger.Println("Using GPS simulator (device: /dev/gps-sim)")
		p.logger.Println("Simulation: Starting at Golden Gate Bridge, moving east at 60 mph")
		p.logger.Println("Start time: 2026-01-01 00:00:00 UTC")
		return p.runSimulator(ctx, topic)
	}

	// Open real serial port
	port, err := p.openSerialPort(ctx)
	if err != nil {
		return fmt.Errorf("failed to open serial port: %w", err)
	}
	defer port.Close()

	p.logger.Printf("Opened serial port %s successfully", p.config.Device)

	// Read and publish GPS data
	return p.readAndPublish(ctx, bufio.NewScanner(port), topic, p.config.Device)
}

// GetStatistics returns current statistics
func (p *Publisher) GetStatistics() (lineCount, errorCount int64) {
	return p.lineCount, p.errorCount
}

// connectNATS connects to NATS with retry logic
func (p *Publisher) connectNATS(ctx context.Context) (*nats.Conn, error) {
	var nc *nats.Conn
	var err error

	for i := 0; i < p.config.MaxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		nc, err = nats.Connect(p.config.NATSURL,
			nats.MaxReconnects(-1),
			nats.ReconnectWait(2*time.Second),
			nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
				if err != nil {
					p.logger.Printf("NATS disconnected: %v", err)
				}
			}),
			nats.ReconnectHandler(func(nc *nats.Conn) {
				p.logger.Printf("NATS reconnected to %s", nc.ConnectedUrl())
			}),
		)

		if err == nil {
			return nc, nil
		}

		p.logger.Printf("NATS connection attempt %d/%d failed: %v", i+1, p.config.MaxRetries, err)

		if i < p.config.MaxRetries-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}

	return nil, fmt.Errorf("exhausted %d retry attempts: %w", p.config.MaxRetries, err)
}

// openSerialPort opens the serial port with retry logic
func (p *Publisher) openSerialPort(ctx context.Context) (serial.Port, error) {
	mode := &serial.Mode{
		BaudRate: p.config.BaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	var port serial.Port
	var err error

	for i := 0; i < p.config.MaxRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		port, err = serial.Open(p.config.Device, mode)
		if err == nil {
			return port, nil
		}

		p.logger.Printf("Serial port open attempt %d/%d failed: %v", i+1, p.config.MaxRetries, err)

		if i < p.config.MaxRetries-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}

	return nil, fmt.Errorf("exhausted %d retry attempts: %w", p.config.MaxRetries, err)
}

// readAndPublish reads from scanner and publishes to NATS
func (p *Publisher) readAndPublish(ctx context.Context, scanner *bufio.Scanner, topic, deviceName string) error {
	lastLogTime := time.Now()

	p.logger.Println("GPS Publisher running...")

	for {
		select {
		case <-ctx.Done():
			p.logger.Printf("Shutting down... Published %d sentences (%d errors)", p.lineCount, p.errorCount)
			return nil
		default:
		}

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("error reading from serial port: %w", err)
			}
			return nil
		}

		line := strings.TrimSpace(scanner.Text())

		if line == "" {
			continue
		}

		if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "!") {
			p.logger.Printf("Skipping non-NMEA line: %s", line)
			continue
		}

		p.lineCount++

		msg := GPSMessage{
			Sentence:  line,
			Timestamp: time.Now().UTC(),
			Source:    deviceName,
		}

		data, err := json.Marshal(msg)
		if err != nil {
			p.logger.Printf("Error marshaling message: %v", err)
			p.errorCount++
			continue
		}

		if err := p.nc.Publish(topic, data); err != nil {
			p.logger.Printf("Error publishing message: %v", err)
			p.errorCount++
			continue
		}

		if p.lineCount%100 == 0 || time.Since(lastLogTime) > 10*time.Second {
			p.logger.Printf("Published %d GPS sentences (errors: %d)", p.lineCount, p.errorCount)
			lastLogTime = time.Now()
		}
	}
}

// runSimulator runs the GPS simulator
func (p *Publisher) runSimulator(ctx context.Context, topic string) error {
	sim := NewSimulator()
	scanner := sim.Scanner(ctx)

	return p.readAndPublish(ctx, scanner, topic, "/dev/gps-sim")
}
