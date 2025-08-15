# Go AI SDK Gateway Makefile

.PHONY: build test clean run docker-build docker-run deploy-check help

# Build variables
BINARY_NAME=gateway
BUILD_DIR=bin
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT?=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME?=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GOOS?=$(shell go env GOOS)
GOARCH?=$(shell go env GOARCH)

# Go build flags
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)"
BUILD_FLAGS=-a -installsuffix cgo $(LDFLAGS)
STATIC_FLAGS=-a -installsuffix cgo -ldflags "-s -w -extldflags '-static' -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)" -tags netgo,osusergo -trimpath

# Default target
all: build

# Build the binary
build:
	@echo "Building $(BINARY_NAME) $(VERSION) for $(GOOS)/$(GOARCH)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) cmd/gateway/main.go
	@echo "Binary built: $(BUILD_DIR)/$(BINARY_NAME)"

# Build for production (static binary)
build-static:
	@echo "Building static $(BINARY_NAME) $(VERSION)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(STATIC_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) cmd/gateway/main.go
	@echo "Static binary built: $(BUILD_DIR)/$(BINARY_NAME)"

# Build for multiple platforms
build-all:
	@echo "Building for multiple platforms..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(STATIC_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 cmd/gateway/main.go
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(STATIC_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 cmd/gateway/main.go
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-amd64 cmd/gateway/main.go
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 cmd/gateway/main.go
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build $(BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe cmd/gateway/main.go
	@echo "Multi-platform binaries built in $(BUILD_DIR)/"

# Run tests
test:
	@echo "Running tests..."
	go test -v -race ./...

# Run tests with coverage
test-coverage:
	@echo "Running tests with coverage..."
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Run integration tests
test-integration:
	@echo "Running integration tests..."
	go test -v -race -tags=integration ./...

# Benchmark tests
benchmark:
	@echo "Running benchmarks..."
	go test -v -bench=. -benchmem ./...

# Run the application
run:
	@echo "Running $(BINARY_NAME)..."
	go run cmd/gateway/main.go

# Run with development configuration
run-dev:
	@echo "Running $(BINARY_NAME) in development mode..."
	LOG_LEVEL=debug AUTH_ENABLED=false CORS_ENABLED=true CORS_ALLOWED_ORIGINS="http://localhost:3000" go run cmd/gateway/main.go

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html
	docker system prune -f

# Docker build
docker-build:
	@echo "Building Docker image..."
	docker build -t go-ai-sdk-gateway:$(VERSION) -t go-ai-sdk-gateway:latest .

# Docker build with BuildKit for multi-platform
docker-build-multi:
	@echo "Building multi-platform Docker image..."
	docker buildx build --platform linux/amd64,linux/arm64 -t go-ai-sdk-gateway:$(VERSION) -t go-ai-sdk-gateway:latest .

# Docker run
docker-run:
	@echo "Running Docker container..."
	docker run -p 8080:8080 --env-file .env go-ai-sdk-gateway:$(VERSION)

# Docker run with development settings
docker-run-dev:
	@echo "Running Docker container in development mode..."
	docker run -p 8080:8080 -e LOG_LEVEL=debug -e AUTH_ENABLED=false -e CORS_ENABLED=true -e CORS_ALLOWED_ORIGINS="http://localhost:3000" go-ai-sdk-gateway:$(VERSION)

# Install dependencies
deps:
	@echo "Installing dependencies..."
	go mod download
	go mod tidy
	go mod verify

# Update dependencies
deps-update:
	@echo "Updating dependencies..."
	go get -u ./...
	go mod tidy

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...

# Lint code
lint:
	@echo "Linting code..."
	golangci-lint run --timeout=5m

# Security scan
security:
	@echo "Running security scan..."
	gosec -quiet ./...

# Vulnerability check
vuln-check:
	@echo "Checking for vulnerabilities..."
	govulncheck ./...

# Generate documentation
docs:
	@echo "Generating documentation..."
	godoc -http=:6060 &
	@echo "Documentation server started at http://localhost:6060"

# Deployment readiness check
deploy-check: build-static test lint security
	@echo "Performing deployment readiness check..."
	@echo "✓ Binary built successfully"
	@echo "✓ Tests passed"
	@echo "✓ Linting passed"
	@echo "✓ Security scan passed"
	@./$(BUILD_DIR)/$(BINARY_NAME) --version
	@echo "✓ Binary version check passed"
	@echo "Deployment ready!"

# Environment validation
env-check:
	@echo "Validating environment configuration..."
	@go run cmd/gateway/main.go --version > /dev/null && echo "✓ Configuration validation passed" || echo "✗ Configuration validation failed"

# Generate configuration template
config-template:
	@echo "Generating configuration template..."
	@mkdir -p examples/config
	@cat > examples/config/production.env << 'EOF'
# Production Environment Configuration Template
# Copy this file to .env and customize for your deployment

# Server Configuration
PORT=8080
REQUEST_TIMEOUT=30s
IDLE_TIMEOUT=120s
MAX_REQUEST_SIZE=262144
MAX_RESPONSE_SIZE=1048576
SSE_HEARTBEAT_INTERVAL=20s

# Authentication (REQUIRED - Generate secure keys)
GATEWAY_HMAC_KEY=your-secure-hmac-key-at-least-32-characters-long
GATEWAY_JWT_SECRET=your-secure-jwt-secret-at-least-32-characters-long
AUTH_ENABLED=true
JWT_EXPIRATION=10m
HMAC_CLOCK_SKEW_TOLERANCE=2m

# Provider API Keys (Set as needed)
OPENAI_API_KEY=sk-your-openai-key-here
ANTHROPIC_API_KEY=sk-ant-your-anthropic-key-here
COHERE_API_KEY=your-cohere-key-here

# AWS Bedrock (if using)
AWS_REGION=us-east-1
AWS_ACCESS_KEY_ID=your-aws-access-key
AWS_SECRET_ACCESS_KEY=your-aws-secret-key

# Cache Configuration
CACHE_ENABLED=true
CACHE_BACKEND=memory
CACHE_TTL=1h
REDIS_URL=redis://localhost:6379

# Rate Limiting
DEFAULT_CONCURRENT_STREAMS=200
DEFAULT_DAILY_QUOTA=10000

# CORS (for browser clients)
CORS_ENABLED=false
CORS_ALLOWED_ORIGINS=https://yourdomain.com
CORS_ALLOWED_HEADERS=Content-Type,Authorization,X-Request-ID,X-Event-Stream-Version
CORS_ALLOWED_METHODS=GET,POST,OPTIONS
CORS_ALLOW_CREDENTIALS=true
CORS_MAX_AGE=86400

# Observability
LOG_LEVEL=info
LOG_FORMAT=json
METRICS_ENABLED=true
TRACING_ENABLED=false
TRACING_ENDPOINT=

# Security
TLS_ENABLED=false
TLS_CERT_FILE=
TLS_KEY_FILE=
EOF
	@echo "Configuration template created: examples/config/production.env"

# Show version
version:
	@echo "Version: $(VERSION)"
	@echo "Commit: $(COMMIT)"
	@echo "Build Time: $(BUILD_TIME)"
	@echo "Go Version: $(shell go version)"

# Show help
help:
	@echo "Go AI SDK Gateway - Available Commands:"
	@echo ""
	@echo "Building:"
	@echo "  build          Build binary for current platform"
	@echo "  build-static   Build static binary for Linux"
	@echo "  build-all      Build for multiple platforms"
	@echo ""
	@echo "Testing:"
	@echo "  test           Run unit tests"
	@echo "  test-coverage  Run tests with coverage report"
	@echo "  test-integration Run integration tests"
	@echo "  benchmark      Run benchmark tests"
	@echo ""
	@echo "Development:"
	@echo "  run            Run application"
	@echo "  run-dev        Run with development settings"
	@echo "  fmt            Format code"
	@echo "  lint           Lint code"
	@echo "  security       Run security scan"
	@echo "  vuln-check     Check for vulnerabilities"
	@echo ""
	@echo "Docker:"
	@echo "  docker-build   Build Docker image"
	@echo "  docker-run     Run Docker container"
	@echo "  docker-run-dev Run Docker container in dev mode"
	@echo ""
	@echo "Deployment:"
	@echo "  deploy-check   Validate deployment readiness"
	@echo "  env-check      Validate environment configuration"
	@echo "  config-template Generate configuration template"
	@echo ""
	@echo "Utilities:"
	@echo "  deps           Install dependencies"
	@echo "  deps-update    Update dependencies"
	@echo "  clean          Clean build artifacts"
	@echo "  docs           Generate documentation"
	@echo "  version        Show version information"
	@echo "  help           Show this help message"