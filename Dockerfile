# Build stage
FROM golang:1.23-alpine AS builder

# Install git and ca-certificates for version info and HTTPS
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

# Copy go mod files first for better caching
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Copy source code
COPY . .

# Build the binary with embedded configurations
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -a -installsuffix cgo \
    -ldflags "-s -w -extldflags '-static' \
        -X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo 'dev') \
        -X main.commit=$(git rev-parse --short HEAD 2>/dev/null || echo 'unknown') \
        -X main.buildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -tags netgo,osusergo \
    -trimpath \
    -o gateway cmd/gateway/main.go

# Verify the binary
RUN ./gateway --version

# Final stage - use distroless for minimal attack surface
FROM gcr.io/distroless/static-debian12:nonroot

# Copy ca-certificates and timezone data from builder
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Copy the binary (configurations are embedded)
COPY --from=builder /app/gateway /gateway

# Use non-root user (distroless provides this)
USER nonroot:nonroot

# Expose port (configurable via PORT env var)
EXPOSE 8080

# Health check using the binary itself
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/gateway", "--version"]

# Set default environment variables
ENV PORT=8080
ENV LOG_LEVEL=info
ENV LOG_FORMAT=json
ENV AUTH_ENABLED=true
ENV CORS_ENABLED=false
ENV CACHE_ENABLED=true
ENV METRICS_ENABLED=true
ENV TRACING_ENABLED=false

# Run the binary
ENTRYPOINT ["/gateway"]