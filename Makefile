.PHONY: help build build-native build-container build-publisher build-logger clean test fmt vet run-native run-publisher run-logger install deps

# Deployment mode
#   native    - Build as importable library for integration (RECOMMENDED, TESTED)
#   container - Build standalone binaries for containers (NOT YET TESTED)
MODE ?= native

# Default target
help:
	@echo "Gorai GPS Service - Build & Deploy"
	@echo ""
	@echo "Deployment Modes:"
	@echo "  native    - Library mode for integration into single binary (RECOMMENDED, TESTED)"
	@echo "  container - Standalone binaries for containers (NOT YET TESTED)"
	@echo ""
	@echo "Usage:"
	@echo "  make build            - Build for current mode (default: native)"
	@echo "  make build-native     - Build native mode example"
	@echo "  make build-container  - Build container mode binaries (⚠️  untested)"
	@echo "  make run-native       - Run native mode example"
	@echo "  make test             - Run tests"
	@echo "  make fmt              - Format code"
	@echo "  make vet              - Run go vet"
	@echo "  make deps             - Download dependencies"
	@echo "  make clean            - Clean built artifacts"
	@echo ""
	@echo "Container mode (⚠️  not yet tested):"
	@echo "  make build-publisher  - Build GPS publisher binary"
	@echo "  make build-logger     - Build GPS logger binary"
	@echo "  make run-publisher    - Run publisher"
	@echo "  make run-logger       - Run logger"

# Build for current mode
build:
ifeq ($(MODE),native)
	@$(MAKE) build-native
else ifeq ($(MODE),container)
	@$(MAKE) build-container
else
	@echo "Unknown MODE: $(MODE). Use 'native' or 'container'"
	@exit 1
endif

# Build native mode (RECOMMENDED)
build-native:
	@echo "Building native mode example..."
	@mkdir -p bin
	go build -o bin/gps-native ./examples/native
	@echo "✓ Built bin/gps-native"
	@echo ""
	@echo "Run with: ./bin/gps-native (or make run-native)"

# Build container mode (⚠️  NOT YET TESTED)
build-container: build-publisher build-logger
	@echo ""
	@echo "⚠️  WARNING: Container mode binaries are NOT YET TESTED"
	@echo "   These are for future container deployment (podman/k3s)"
	@echo "   For production use, use native mode: make build-native"

# Build GPS publisher (container mode)
build-publisher:
	@echo "Building GPS Publisher (container mode)..."
	@mkdir -p bin
	go build -o bin/gps-publisher ./cmd/gps-publisher
	@echo "✓ Built bin/gps-publisher"

# Build GPS logger (container mode)
build-logger:
	@echo "Building GPS Logger (container mode)..."
	@mkdir -p bin
	go build -o bin/gps-logger ./cmd/gps-logger
	@echo "✓ Built bin/gps-logger"

# Install binaries to GOPATH/bin
install:
	@echo "Installing binaries..."
	go install ./cmd/gps-publisher
	go install ./cmd/gps-logger
	go install ./examples/native
	@echo "✓ Installed to GOPATH/bin"

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	go mod download
	@echo "✓ Dependencies downloaded"

# Run native mode example (RECOMMENDED)
run-native: build-native
	@echo "Running native mode example..."
	@echo "Note: Requires NATS server running (nats-server)"
	@echo ""
	./bin/gps-native

# Run GPS publisher (container mode, ⚠️  untested)
run-publisher: build-publisher
	@echo "⚠️  Running container mode publisher (untested)"
	@echo "Note: Requires GPS device on /dev/ttyUSB0 or set GPS_DEVICE env var"
	@echo "      Use GPS_DEVICE=/dev/gps-sim for simulator"
	./bin/gps-publisher

# Run GPS logger (container mode, ⚠️  untested)
run-logger: build-logger
	@echo "⚠️  Running container mode logger (untested)"
	./bin/gps-logger

# Run tests
test:
	@echo "Running tests..."
	go test -v -race ./pkg/...
	go test -v -race ./cmd/...
	go test -v -race ./examples/...

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...
	@echo "✓ Code formatted"

# Run go vet
vet:
	@echo "Running go vet..."
	go vet ./...
	@echo "✓ Vet passed"

# Clean built artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	go clean
	@echo "✓ Cleaned"

# Development workflow - format, vet, and build
dev: fmt vet build-native
	@echo "✓ Development build complete"

# Show current mode
show-mode:
	@echo "Current deployment mode: $(MODE)"
	@echo ""
	@echo "Available modes:"
	@echo "  native    - Library integration (RECOMMENDED, TESTED)"
	@echo "  container - Standalone binaries (NOT YET TESTED)"
	@echo ""
	@echo "Change with: make build MODE=container"
