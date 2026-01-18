.PHONY: help build build-publisher build-logger clean test fmt vet run-publisher run-logger install deps

# Default target
help:
	@echo "Gorai GPS Service - Build & Test"
	@echo ""
	@echo "Usage:"
	@echo "  make build           - Build both binaries"
	@echo "  make build-publisher - Build GPS publisher"
	@echo "  make build-logger    - Build GPS logger"
	@echo "  make install         - Install binaries to GOPATH/bin"
	@echo "  make run-publisher   - Run publisher (requires GPS on /dev/ttyUSB0)"
	@echo "  make run-logger      - Run logger"
	@echo "  make test            - Run tests"
	@echo "  make fmt             - Format code"
	@echo "  make vet             - Run go vet"
	@echo "  make deps            - Download dependencies"
	@echo "  make clean           - Clean built artifacts"

# Build both binaries
build: build-publisher build-logger

# Build GPS publisher
build-publisher:
	@echo "Building GPS Publisher..."
	cd gps-publisher && go build -o ../bin/gps-publisher .
	@echo "✓ Built bin/gps-publisher"

# Build GPS logger
build-logger:
	@echo "Building GPS Logger..."
	cd gps-logger && go build -o ../bin/gps-logger .
	@echo "✓ Built bin/gps-logger"

# Install binaries to GOPATH/bin
install:
	@echo "Installing binaries..."
	cd gps-publisher && go install .
	cd gps-logger && go install .
	@echo "✓ Installed to GOPATH/bin"

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	cd gps-publisher && go mod download
	cd gps-logger && go mod download
	@echo "✓ Dependencies downloaded"

# Run GPS publisher (requires actual GPS hardware)
run-publisher: build-publisher
	@echo "Running GPS Publisher..."
	@echo "Note: Requires GPS device on /dev/ttyUSB0 or set GPS_DEVICE env var"
	./bin/gps-publisher

# Run GPS logger
run-logger: build-logger
	@echo "Running GPS Logger..."
	./bin/gps-logger

# Run tests
test:
	@echo "Running tests..."
	cd gps-publisher && go test -v -race ./...
	cd gps-logger && go test -v -race ./...

# Format code
fmt:
	@echo "Formatting code..."
	cd gps-publisher && go fmt ./...
	cd gps-logger && go fmt ./...
	@echo "✓ Code formatted"

# Run go vet
vet:
	@echo "Running go vet..."
	cd gps-publisher && go vet ./...
	cd gps-logger && go vet ./...
	@echo "✓ Vet passed"

# Clean built artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	cd gps-publisher && go clean
	cd gps-logger && go clean
	@echo "✓ Cleaned"

# Development workflow - format, vet, and build
dev: fmt vet build
	@echo "✓ Development build complete"
