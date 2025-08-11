# Go AI SDK Makefile

# Build variables
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

# Build flags for static binary
LDFLAGS = -ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)"
BUILD_FLAGS = -a -installsuffix cgo

# Directories
BIN_DIR = bin
CMD_DIR = cmd

.PHONY: all build clean test lint fmt vet deps gateway

# Default target
all: build

# Build all binaries
build: gateway

# Build gateway binary
gateway:
	@echo "Building gateway..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=linux go build $(BUILD_FLAGS) $(LDFLAGS) -o $(BIN_DIR)/gateway $(CMD_DIR)/gateway/main.go

# Build for current platform
gateway-local:
	@echo "Building gateway for local platform..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build $(LDFLAGS) -o $(BIN_DIR)/gateway $(CMD_DIR)/gateway/main.go

# Run tests
test:
	@echo "Running tests..."
	go test -v -race ./...

# Run tests with coverage
test-coverage:
	@echo "Running tests with coverage..."
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Lint code
lint:
	@echo "Running linter..."
	golangci-lint run

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...

# Vet code
vet:
	@echo "Vetting code..."
	go vet ./...

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	go mod download
	go mod tidy

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf $(BIN_DIR)
	rm -f coverage.out coverage.html

# Install development tools
install-tools:
	@echo "Installing development tools..."
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Run gateway locally
run-gateway: gateway-local
	@echo "Running gateway..."
	./$(BIN_DIR)/gateway

# Show version
version:
	@echo "Version: $(VERSION)"
	@echo "Commit: $(COMMIT)"
	@echo "Build Time: $(BUILD_TIME)"

# Help
help:
	@echo "Available targets:"
	@echo "  all           - Build all binaries (default)"
	@echo "  build         - Build all binaries"
	@echo "  gateway       - Build gateway binary (Linux)"
	@echo "  gateway-local - Build gateway binary (current platform)"
	@echo "  test          - Run tests"
	@echo "  test-coverage - Run tests with coverage"
	@echo "  lint          - Run linter"
	@echo "  fmt           - Format code"
	@echo "  vet           - Vet code"
	@echo "  deps          - Download dependencies"
	@echo "  clean         - Clean build artifacts"
	@echo "  install-tools - Install development tools"
	@echo "  run-gateway   - Build and run gateway locally"
	@echo "  version       - Show version information"
	@echo "  help          - Show this help"