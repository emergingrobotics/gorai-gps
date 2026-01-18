#!/bin/bash
#
# Test the GPS simulator
# Starts NATS, publisher with simulator, and logger to demonstrate GPS simulation
#

set -e

# Colors for output
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}GPS Simulator Test${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""

# Check if binaries exist
if [ ! -f "./bin/gps-publisher" ] || [ ! -f "./bin/gps-logger" ]; then
    echo -e "${YELLOW}Binaries not found. Building...${NC}"
    make build
    echo ""
fi

# Check if NATS is running
if ! pgrep -x "nats-server" > /dev/null; then
    echo -e "${YELLOW}Starting NATS server...${NC}"
    nats-server -D > /tmp/nats-server.log 2>&1 &
    NATS_PID=$!
    sleep 2
    echo -e "${GREEN}✓ NATS server started (PID: $NATS_PID)${NC}"
    STARTED_NATS=true
else
    echo -e "${GREEN}✓ NATS server already running${NC}"
    STARTED_NATS=false
fi

echo ""

# Cleanup function
cleanup() {
    echo ""
    echo -e "${YELLOW}Stopping GPS publisher and logger...${NC}"
    kill $PUBLISHER_PID 2>/dev/null || true
    kill $LOGGER_PID 2>/dev/null || true

    if [ "$STARTED_NATS" = true ]; then
        echo -e "${YELLOW}Stopping NATS server...${NC}"
        kill $NATS_PID 2>/dev/null || true
    fi

    echo -e "${GREEN}✓ Cleanup complete${NC}"
    exit 0
}

trap cleanup INT TERM

# Start GPS publisher with simulator
echo -e "${BLUE}Starting GPS Publisher with simulator...${NC}"
echo -e "${YELLOW}Device: /dev/gps-sim${NC}"
echo ""
./bin/gps-publisher -device /dev/gps-sim > /tmp/gps-publisher.log 2>&1 &
PUBLISHER_PID=$!
sleep 2

if ! ps -p $PUBLISHER_PID > /dev/null; then
    echo -e "${RED}ERROR: GPS publisher failed to start${NC}"
    cat /tmp/gps-publisher.log
    cleanup
fi

echo -e "${GREEN}✓ GPS Publisher running (PID: $PUBLISHER_PID)${NC}"
echo ""

# Start GPS logger
echo -e "${BLUE}Starting GPS Logger (verbose mode)...${NC}"
echo ""
./bin/gps-logger -verbose > /tmp/gps-logger.log 2>&1 &
LOGGER_PID=$!
sleep 2

if ! ps -p $LOGGER_PID > /dev/null; then
    echo -e "${RED}ERROR: GPS logger failed to start${NC}"
    cat /tmp/gps-logger.log
    cleanup
fi

echo -e "${GREEN}✓ GPS Logger running (PID: $LOGGER_PID)${NC}"
echo ""
echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Simulation Running${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""
echo -e "${GREEN}Simulated GPS Data:${NC}"
echo "  Start: Golden Gate Bridge, San Francisco"
echo "  Position: 37.8199° N, 122.4783° W"
echo "  Speed: 60 mph (52.14 knots) due East"
echo "  Time: Jan 1, 2026, 00:00:00 UTC (increments each second)"
echo ""
echo -e "${YELLOW}Watching GPS sentences (Ctrl+C to stop)...${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""

# Tail the logger output
tail -f /tmp/gps-logger.log | while read line; do
    # Highlight different sentence types
    if [[ "$line" =~ GPGGA ]]; then
        echo -e "${GREEN}$line${NC}"
    elif [[ "$line" =~ GPRMC ]]; then
        echo -e "${BLUE}$line${NC}"
    elif [[ "$line" =~ GPGSV ]]; then
        echo -e "${YELLOW}$line${NC}"
    else
        echo "$line"
    fi
done

# Wait for Ctrl+C
wait
