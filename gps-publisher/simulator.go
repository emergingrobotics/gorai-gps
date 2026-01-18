package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"time"
)

const (
	// Simulation parameters
	startLatitude  = 37.8199  // Golden Gate Bridge
	startLongitude = -122.4783 // Golden Gate Bridge
	speedKnots     = 52.14     // 60 mph in knots
	headingDegrees = 90.0      // Due east
	altitude       = 0.0       // Ground level

	// Earth radius in nautical miles
	earthRadiusNM = 3440.065
)

// Simulator generates realistic GPS NMEA sentences
type Simulator struct {
	startTime time.Time
	latitude  float64
	longitude float64
	heading   float64
	speed     float64
	altitude  float64
	satellites []Satellite
}

// Satellite represents a GPS satellite
type Satellite struct {
	PRN       int     // Pseudo-random noise code
	Elevation int     // Elevation in degrees (0-90)
	Azimuth   int     // Azimuth in degrees (0-359)
	SNR       int     // Signal-to-noise ratio (0-99, 0 means not tracking)
}

// NewSimulator creates a new GPS simulator
func NewSimulator() *Simulator {
	// Start time: Jan 1, 2026, 00:00:00 UTC
	startTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Initialize with 12 satellites (realistic GPS constellation)
	satellites := []Satellite{
		{PRN: 2, Elevation: 65, Azimuth: 144, SNR: 0},
		{PRN: 16, Elevation: 64, Azimuth: 261, SNR: 0},
		{PRN: 17, Elevation: 61, Azimuth: 247, SNR: 0},
		{PRN: 26, Elevation: 61, Azimuth: 255, SNR: 0},
		{PRN: 25, Elevation: 43, Azimuth: 290, SNR: 0},
		{PRN: 19, Elevation: 41, Azimuth: 97, SNR: 0},
		{PRN: 5, Elevation: 29, Azimuth: 105, SNR: 0},
		{PRN: 12, Elevation: 28, Azimuth: 145, SNR: 0},
		{PRN: 4, Elevation: 27, Azimuth: 60, SNR: 0},
		{PRN: 30, Elevation: 21, Azimuth: 326, SNR: 0},
		{PRN: 11, Elevation: 19, Azimuth: 79, SNR: 0},
		{PRN: 14, Elevation: 16, Azimuth: 356, SNR: 0},
	}

	return &Simulator{
		startTime:  startTime,
		latitude:   startLatitude,
		longitude:  startLongitude,
		heading:    headingDegrees,
		speed:      speedKnots,
		altitude:   altitude,
		satellites: satellites,
	}
}

// Read implements io.Reader interface for the simulator
func (s *Simulator) Read(p []byte) (n int, err error) {
	// This should not be called directly - use the scanner interface
	return 0, fmt.Errorf("use scanner interface instead")
}

// Close implements io.Closer interface
func (s *Simulator) Close() error {
	return nil
}

// Scanner returns a bufio.Scanner that generates NMEA sentences
func (s *Simulator) Scanner(ctx context.Context) *bufio.Scanner {
	reader, writer := io.Pipe()

	go func() {
		defer writer.Close()

		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		sequenceNum := 0

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				currentTime := s.startTime.Add(time.Duration(sequenceNum) * time.Second)

				// Update position based on speed and heading
				s.updatePosition(1.0) // 1 second elapsed

				// Generate NMEA sentences
				sentences := s.generateNMEASentences(currentTime, sequenceNum)

				for _, sentence := range sentences {
					if _, err := writer.Write([]byte(sentence + "\n")); err != nil {
						return
					}
				}

				sequenceNum++
			}
		}
	}()

	return bufio.NewScanner(reader)
}

// updatePosition updates the simulator's position based on speed and heading
func (s *Simulator) updatePosition(elapsedSeconds float64) {
	// Distance traveled in nautical miles
	distanceNM := s.speed * (elapsedSeconds / 3600.0)

	// Convert to radians
	lat1 := s.latitude * math.Pi / 180.0
	lon1 := s.longitude * math.Pi / 180.0
	heading := s.heading * math.Pi / 180.0

	// Calculate new position using great circle navigation
	// lat2 = asin(sin(lat1)*cos(d) + cos(lat1)*sin(d)*cos(heading))
	// lon2 = lon1 + atan2(sin(heading)*sin(d)*cos(lat1), cos(d)-sin(lat1)*sin(lat2))

	d := distanceNM / earthRadiusNM // Angular distance

	lat2 := math.Asin(math.Sin(lat1)*math.Cos(d) +
	                   math.Cos(lat1)*math.Sin(d)*math.Cos(heading))

	lon2 := lon1 + math.Atan2(math.Sin(heading)*math.Sin(d)*math.Cos(lat1),
	                           math.Cos(d)-math.Sin(lat1)*math.Sin(lat2))

	// Convert back to degrees
	s.latitude = lat2 * 180.0 / math.Pi
	s.longitude = lon2 * 180.0 / math.Pi
}

// generateNMEASentences generates a complete set of NMEA sentences
func (s *Simulator) generateNMEASentences(currentTime time.Time, sequenceNum int) []string {
	sentences := []string{}

	// Generate GPGSV sentences (satellites in view) - sent every 5 seconds
	if sequenceNum%5 == 0 {
		gpgsvSentences := s.generateGPGSV()
		sentences = append(sentences, gpgsvSentences...)
	}

	// Generate GPRMC (Recommended Minimum)
	sentences = append(sentences, s.generateGPRMC(currentTime))

	// Generate GPGGA (Fix data)
	sentences = append(sentences, s.generateGPGGA(currentTime))

	// Generate GPGSA (DOP and active satellites)
	sentences = append(sentences, s.generateGPGSA())

	return sentences
}

// generateGPGSV generates GPGSV sentences (satellites in view)
func (s *Simulator) generateGPGSV() []string {
	sentences := []string{}

	// GPGSV format: $GPGSV,numMsg,msgNum,numSats,sat1,elev1,azim1,snr1,...*checksum
	numSats := len(s.satellites)
	numMsg := (numSats + 3) / 4 // 4 satellites per message

	for msgNum := 1; msgNum <= numMsg; msgNum++ {
		start := (msgNum - 1) * 4
		end := start + 4
		if end > numSats {
			end = numSats
		}

		sentence := fmt.Sprintf("GPGSV,%d,%d,%d", numMsg, msgNum, numSats)

		for i := start; i < end; i++ {
			sat := s.satellites[i]
			if sat.SNR > 0 {
				sentence += fmt.Sprintf(",%02d,%02d,%03d,%02d", sat.PRN, sat.Elevation, sat.Azimuth, sat.SNR)
			} else {
				sentence += fmt.Sprintf(",%02d,%02d,%03d,", sat.PRN, sat.Elevation, sat.Azimuth)
			}
		}

		// Pad with empty fields if less than 4 satellites in this message
		for i := end - start; i < 4; i++ {
			sentence += ",,,,"
		}

		sentences = append(sentences, addChecksum(sentence))
	}

	return sentences
}

// generateGPRMC generates GPRMC sentence (Recommended Minimum)
func (s *Simulator) generateGPRMC(currentTime time.Time) string {
	// $GPRMC,time,status,lat,N/S,lon,E/W,speed,heading,date,magVar,E/W,mode*checksum

	timeStr := currentTime.Format("150405.000")
	dateStr := currentTime.Format("020106")

	lat := formatLatitude(s.latitude)
	lon := formatLongitude(s.longitude)

	// Status: A = valid, V = invalid (we'll use A since we have a fix)
	status := "A"

	sentence := fmt.Sprintf("GPRMC,%s,%s,%s,%s,%.1f,%.1f,%s,,,A",
		timeStr, status, lat, lon, s.speed, s.heading, dateStr)

	return addChecksum(sentence)
}

// generateGPGGA generates GPGGA sentence (Fix data)
func (s *Simulator) generateGPGGA(currentTime time.Time) string {
	// $GPGGA,time,lat,N/S,lon,E/W,quality,numSats,hdop,altitude,M,geoidSep,M,dgpsAge,dgpsId*checksum

	timeStr := currentTime.Format("150405.000")

	lat := formatLatitude(s.latitude)
	lon := formatLongitude(s.longitude)

	// Fix quality: 0=invalid, 1=GPS fix, 2=DGPS fix
	quality := 1

	// Number of satellites being tracked (use first 8)
	numSats := 8

	// HDOP (horizontal dilution of precision) - typical good value
	hdop := 1.2

	// Geoid separation (height of geoid above WGS84 ellipsoid)
	geoidSep := -25.6 // Typical for San Francisco area

	sentence := fmt.Sprintf("GPGGA,%s,%s,%s,%d,%02d,%.1f,%.1f,M,%.1f,M,,",
		timeStr, lat, lon, quality, numSats, hdop, s.altitude, geoidSep)

	return addChecksum(sentence)
}

// generateGPGSA generates GPGSA sentence (DOP and active satellites)
func (s *Simulator) generateGPGSA() string {
	// $GPGSA,mode,fixType,sat1,sat2,...,sat12,pdop,hdop,vdop*checksum

	// Mode: M = manual, A = automatic
	mode := "A"

	// Fix type: 1 = no fix, 2 = 2D fix, 3 = 3D fix
	fixType := 3

	sentence := fmt.Sprintf("GPGSA,%s,%d", mode, fixType)

	// Add active satellites (use first 8)
	for i := 0; i < 8; i++ {
		if i < len(s.satellites) {
			sentence += fmt.Sprintf(",%02d", s.satellites[i].PRN)
		} else {
			sentence += ","
		}
	}

	// Pad remaining satellite slots
	for i := 8; i < 12; i++ {
		sentence += ","
	}

	// DOP values (dilution of precision)
	pdop := 2.5 // Position DOP
	hdop := 1.3 // Horizontal DOP
	vdop := 2.1 // Vertical DOP

	sentence += fmt.Sprintf(",%.1f,%.1f,%.1f", pdop, hdop, vdop)

	return addChecksum(sentence)
}

// formatLatitude formats latitude to NMEA format (DDMM.MMMM,N/S)
func formatLatitude(lat float64) string {
	ns := "N"
	if lat < 0 {
		ns = "S"
		lat = -lat
	}

	degrees := int(lat)
	minutes := (lat - float64(degrees)) * 60.0

	return fmt.Sprintf("%02d%08.5f,%s", degrees, minutes, ns)
}

// formatLongitude formats longitude to NMEA format (DDDMM.MMMM,E/W)
func formatLongitude(lon float64) string {
	ew := "E"
	if lon < 0 {
		ew = "W"
		lon = -lon
	}

	degrees := int(lon)
	minutes := (lon - float64(degrees)) * 60.0

	return fmt.Sprintf("%03d%08.5f,%s", degrees, minutes, ew)
}

// addChecksum adds NMEA checksum to a sentence
func addChecksum(sentence string) string {
	// Calculate XOR checksum of all characters between $ and *
	checksum := byte(0)
	for i := 0; i < len(sentence); i++ {
		checksum ^= sentence[i]
	}

	return fmt.Sprintf("$%s*%02X", sentence, checksum)
}
