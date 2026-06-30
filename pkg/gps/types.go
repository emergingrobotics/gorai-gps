// Package gps defines shared types for the gorai-gps module.
//
// This package has zero gorai framework dependencies, making it importable
// by any consumer that needs to parse or produce GPS messages.
package gps

import "time"

// GPSMessage represents a single NMEA sentence with metadata.
// Wire-compatible with the existing publisher.GPSMessage format.
type GPSMessage struct {
	Sentence  string    `json:"sentence"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}
