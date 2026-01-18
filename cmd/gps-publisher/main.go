// ⚠️  CONTAINER MODE - NOT YET TESTED
// This standalone binary is for container deployment (podman/k3s).
// For production use, see examples/native/ for native mode integration.

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/gorai/gorai-gps/pkg/gps/publisher"
)

const (
	defaultNATSURL   = "nats://localhost:4222"
	defaultDevice    = "/dev/ttyUSB0"
	defaultBaudRate  = 9600
	defaultNamespace = "gorai"
	defaultRobotName = "robot"
)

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

	// Create and start publisher
	pub, err := publisher.New(cfg)
	if err != nil {
		log.Fatalf("Failed to create publisher: %v", err)
	}

	log.Printf("Starting GPS Publisher...")
	log.Printf("  NATS URL: %s", cfg.NATSURL)
	log.Printf("  Serial Device: %s", cfg.Device)
	log.Printf("  Baud Rate: %d", cfg.BaudRate)
	log.Printf("  Namespace: %s", cfg.Namespace)
	log.Printf("  Robot Name: %s", cfg.RobotName)

	if err := pub.Start(ctx); err != nil {
		log.Fatalf("Error: %v", err)
	}

	log.Println("GPS Publisher stopped")
}

func parseFlags() *publisher.Config {
	cfg := &publisher.Config{}

	flag.StringVar(&cfg.NATSURL, "nats-url", getEnv("NATS_URL", defaultNATSURL), "NATS server URL")
	flag.StringVar(&cfg.Device, "device", getEnv("GPS_DEVICE", defaultDevice), "Serial device path")
	flag.IntVar(&cfg.BaudRate, "baud-rate", getEnvInt("GPS_BAUD_RATE", defaultBaudRate), "Serial baud rate")
	flag.StringVar(&cfg.Namespace, "namespace", getEnv("GORAI_NAMESPACE", defaultNamespace), "NATS topic namespace")
	flag.StringVar(&cfg.RobotName, "robot-name", getEnv("GORAI_ROBOT_NAME", defaultRobotName), "Robot name")
	flag.IntVar(&cfg.MaxRetries, "max-retries", 30, "Maximum connection retry attempts")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "⚠️  CONTAINER MODE - NOT YET TESTED\n\n")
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
		fmt.Fprintf(os.Stderr, "\n⚠️  For production use, see examples/native/ for native mode integration.\n")
	}

	flag.Parse()
	return cfg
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
