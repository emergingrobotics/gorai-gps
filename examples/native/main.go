// Native Mode Example
//
// This example shows how to use the GPS service as a Go library
// integrated into a single binary (like gorai-lite).
//
// This is the RECOMMENDED and TESTED deployment mode.

package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gorai/gorai-gps/pkg/gps/logger"
	"github.com/gorai/gorai-gps/pkg/gps/publisher"
)

func main() {
	log.Println("Starting Gorai GPS Service (Native Mode)")
	log.Println("=========================================")
	log.Println("")

	// Setup context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Received shutdown signal...")
		cancel()
	}()

	// Start GPS publisher in a goroutine
	pubConfig := &publisher.Config{
		NATSURL:   "nats://localhost:4222",
		Device:    "/dev/gps-sim", // Use simulator for demo
		Namespace: "gorai",
		RobotName: "native-example",
	}

	pub, err := publisher.New(pubConfig)
	if err != nil {
		log.Fatalf("Failed to create publisher: %v", err)
	}

	go func() {
		log.Println("Starting GPS Publisher...")
		if err := pub.Start(ctx); err != nil && err != context.Canceled {
			log.Printf("Publisher error: %v", err)
		}
	}()

	// Start GPS logger in main goroutine (or another goroutine)
	logConfig := &logger.Config{
		NATSURL:   "nats://localhost:4222",
		Namespace: "gorai",
		RobotName: "native-example",
		Verbose:   true,
	}

	lgr, err := logger.New(logConfig)
	if err != nil {
		log.Fatalf("Failed to create logger: %v", err)
	}

	log.Println("Starting GPS Logger...")
	if err := lgr.Start(ctx); err != nil && err != context.Canceled {
		log.Printf("Logger error: %v", err)
	}

	// Print statistics before exiting
	pubLines, pubErrors := pub.GetStatistics()
	logMsgs, logErrors := lgr.GetStatistics()

	log.Println("")
	log.Println("Final Statistics:")
	log.Printf("  Publisher: %d sentences published (%d errors)", pubLines, pubErrors)
	log.Printf("  Logger: %d messages received (%d errors)", logMsgs, logErrors)
	log.Println("")
	log.Println("GPS Service stopped")
}
