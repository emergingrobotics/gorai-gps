package nmea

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
	startLatitude  = 37.8199   // Golden Gate Bridge
	startLongitude = -122.4783 // Golden Gate Bridge
	speedKnots     = 52.14     // 60 mph in knots
	headingDegrees = 90.0      // Due east
	simAltitude    = 0.0       // Ground level

	// Earth radius in nautical miles
	earthRadiusNM = 3440.065
)

// Simulator generates realistic GPS NMEA sentences.
type Simulator struct {
	startTime  time.Time
	latitude   float64
	longitude  float64
	heading    float64
	speed      float64
	altitude   float64
	satellites []satellite
}

type satellite struct {
	PRN       int
	Elevation int
	Azimuth   int
	SNR       int
}

// NewSimulator creates a new GPS simulator.
func NewSimulator() *Simulator {
	startTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	sats := []satellite{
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
		altitude:   simAltitude,
		satellites: sats,
	}
}

// Scanner returns a bufio.Scanner that generates NMEA sentences at 1 Hz.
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
				s.updatePosition(1.0)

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

func (s *Simulator) updatePosition(elapsedSeconds float64) {
	distanceNM := s.speed * (elapsedSeconds / 3600.0)

	lat1 := s.latitude * math.Pi / 180.0
	lon1 := s.longitude * math.Pi / 180.0
	heading := s.heading * math.Pi / 180.0

	d := distanceNM / earthRadiusNM

	lat2 := math.Asin(math.Sin(lat1)*math.Cos(d) +
		math.Cos(lat1)*math.Sin(d)*math.Cos(heading))

	lon2 := lon1 + math.Atan2(math.Sin(heading)*math.Sin(d)*math.Cos(lat1),
		math.Cos(d)-math.Sin(lat1)*math.Sin(lat2))

	s.latitude = lat2 * 180.0 / math.Pi
	s.longitude = lon2 * 180.0 / math.Pi
}

func (s *Simulator) generateNMEASentences(currentTime time.Time, sequenceNum int) []string {
	var sentences []string

	if sequenceNum%5 == 0 {
		sentences = append(sentences, s.generateGPGSV()...)
	}

	sentences = append(sentences, s.generateGPRMC(currentTime))
	sentences = append(sentences, s.generateGPGGA(currentTime))
	sentences = append(sentences, s.generateGPGSA())

	return sentences
}

func (s *Simulator) generateGPGSV() []string {
	var sentences []string

	numSats := len(s.satellites)
	numMsg := (numSats + 3) / 4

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

		for i := end - start; i < 4; i++ {
			sentence += ",,,,"
		}

		sentences = append(sentences, addChecksum(sentence))
	}

	return sentences
}

func (s *Simulator) generateGPRMC(currentTime time.Time) string {
	timeStr := currentTime.Format("150405.000")
	dateStr := currentTime.Format("020106")

	lat := formatLatitude(s.latitude)
	lon := formatLongitude(s.longitude)

	sentence := fmt.Sprintf("GPRMC,%s,A,%s,%s,%.1f,%.1f,%s,,,A",
		timeStr, lat, lon, s.speed, s.heading, dateStr)

	return addChecksum(sentence)
}

func (s *Simulator) generateGPGGA(currentTime time.Time) string {
	timeStr := currentTime.Format("150405.000")

	lat := formatLatitude(s.latitude)
	lon := formatLongitude(s.longitude)

	quality := 1
	numSats := 8
	hdop := 1.2
	geoidSep := -25.6

	sentence := fmt.Sprintf("GPGGA,%s,%s,%s,%d,%02d,%.1f,%.1f,M,%.1f,M,,",
		timeStr, lat, lon, quality, numSats, hdop, s.altitude, geoidSep)

	return addChecksum(sentence)
}

func (s *Simulator) generateGPGSA() string {
	sentence := fmt.Sprintf("GPGSA,A,3")

	for i := 0; i < 8; i++ {
		if i < len(s.satellites) {
			sentence += fmt.Sprintf(",%02d", s.satellites[i].PRN)
		} else {
			sentence += ","
		}
	}

	for i := 8; i < 12; i++ {
		sentence += ","
	}

	sentence += fmt.Sprintf(",%.1f,%.1f,%.1f", 2.5, 1.3, 2.1)

	return addChecksum(sentence)
}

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

func addChecksum(sentence string) string {
	checksum := byte(0)
	for i := 0; i < len(sentence); i++ {
		checksum ^= sentence[i]
	}

	return fmt.Sprintf("$%s*%02X", sentence, checksum)
}
