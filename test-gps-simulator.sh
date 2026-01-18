#!/bin/bash
#
# GPS Simulator for testing without hardware
# Creates a virtual serial port and sends fake NMEA sentences
#

set -e

# Check if socat is installed
if ! command -v socat &> /dev/null; then
    echo "Error: socat is not installed"
    echo ""
    echo "Install with:"
    echo "  macOS:  brew install socat"
    echo "  Ubuntu: sudo apt-get install socat"
    echo "  Fedora: sudo dnf install socat"
    exit 1
fi

# Sample NMEA sentences (San Francisco coordinates)
NMEA_DATA=(
    '$GPGGA,123519,3723.4659,N,12202.2696,W,1,08,0.9,18.893,M,-25.669,M,,*7C'
    '$GPRMC,123519,A,3723.4659,N,12202.2696,W,0.0,0.0,180125,,,A*68'
    '$GPGSA,A,3,04,05,,09,12,,,24,,,,,2.5,1.3,2.1*39'
    '$GPGSV,2,1,08,01,40,083,46,02,17,308,41,12,07,344,39,14,22,228,45*75'
    '$GPGLL,3723.4659,N,12202.2696,W,123519,A,A*5C'
    '$GPVTG,054.7,T,034.4,M,005.5,N,010.2,K,A*2E'
)

echo "==================================================================="
echo "GPS Simulator - Testing without hardware"
echo "==================================================================="
echo ""
echo "This script creates two virtual serial ports and sends fake"
echo "NMEA sentences through them for testing."
echo ""
echo "Creating virtual serial ports..."
echo ""

# Create virtual serial port pair
socat -d -d pty,raw,echo=0,link=/tmp/gps-simulator pty,raw,echo=0,link=/tmp/gps-receiver 2>&1 | grep -E "N PTY is" | head -2 | while read line; do
    echo "$line"
done &

SOCAT_PID=$!

# Wait for socat to start
sleep 1

# Check if virtual ports were created
if [[ ! -e /tmp/gps-simulator ]] || [[ ! -e /tmp/gps-receiver ]]; then
    echo "Error: Failed to create virtual serial ports"
    kill $SOCAT_PID 2>/dev/null || true
    exit 1
fi

echo ""
echo "✓ Virtual serial ports created:"
echo "  Simulator: /tmp/gps-simulator (this script writes here)"
echo "  Receiver:  /tmp/gps-receiver (your publisher reads from here)"
echo ""
echo "To test the GPS publisher, run in another terminal:"
echo "  ./bin/gps-publisher -device /tmp/gps-receiver"
echo ""
echo "Press Ctrl+C to stop the simulator..."
echo ""
echo "Sending NMEA sentences..."
echo "-------------------------------------------------------------------"

# Cleanup function
cleanup() {
    echo ""
    echo ""
    echo "Stopping GPS simulator..."
    kill $SOCAT_PID 2>/dev/null || true
    rm -f /tmp/gps-simulator /tmp/gps-receiver
    echo "✓ Cleanup complete"
    exit 0
}

trap cleanup INT TERM

# Send NMEA sentences in a loop
count=1
while true; do
    for sentence in "${NMEA_DATA[@]}"; do
        # Add checksum if not present (basic implementation)
        if [[ ! "$sentence" =~ \*[0-9A-F]{2}$ ]]; then
            sentence="$sentence*00"
        fi

        echo "$sentence" > /tmp/gps-simulator
        echo "[$(date '+%H:%M:%S')] Sent: $sentence"
        sleep 1
    done

    echo "[Batch $count complete, repeating...]"
    ((count++))
    sleep 2
done
