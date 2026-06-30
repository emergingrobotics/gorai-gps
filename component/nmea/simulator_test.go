package nmea

import (
	"context"
	"strings"
	"testing"
	"time"

	gpspkg "github.com/emergingrobotics/gorai-gps/pkg/gps"
)

func TestSimulatorGeneratesValidNMEA(t *testing.T) {
	sim := NewSimulator()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	scanner := sim.Scanner(ctx)

	sentenceCount := 0
	seenTypes := make(map[string]bool)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "$") {
			t.Errorf("non-NMEA line: %q", line)
			continue
		}

		if !gpspkg.ValidateChecksum(line) {
			t.Errorf("invalid checksum: %q", line)
		}

		if len(line) >= 6 {
			seenTypes[line[3:6]] = true
		}

		sentenceCount++
		if sentenceCount >= 15 {
			break
		}
	}

	if sentenceCount < 3 {
		t.Errorf("expected at least 3 sentences, got %d", sentenceCount)
	}

	for _, expected := range []string{"RMC", "GGA", "GSA"} {
		if !seenTypes[expected] {
			t.Errorf("missing sentence type %s", expected)
		}
	}
}

func TestSimulatorStartPosition(t *testing.T) {
	sim := NewSimulator()

	if sim.latitude != startLatitude {
		t.Errorf("start latitude = %f, want %f", sim.latitude, startLatitude)
	}
	if sim.longitude != startLongitude {
		t.Errorf("start longitude = %f, want %f", sim.longitude, startLongitude)
	}
}
