.DEFAULT_GOAL := help

.PHONY: help build test run-tests clean test-race lint

help:
	@echo "Targets:"
	@echo "  build      Verify the module compiles"
	@echo "  test       Run all unit tests"
	@echo "  run-tests  Alias for test"
	@echo "  clean      Remove build artifacts"
	@echo "  test-race  Run tests with race detector"
	@echo "  lint       Run go vet"

build:
	go build ./...

test:
	go test -v ./...

run-tests: test

clean:
	rm -rf bin/ coverage.out coverage.html

test-race:
	go test -race ./...

lint:
	go vet ./...
