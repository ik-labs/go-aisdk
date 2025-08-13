# Gateway HTTP Service

The Gateway HTTP Service provides REST endpoints for the Go AI SDK, enabling centralized provider management, caching, and observability.

## Features

- **REST Endpoints**: `/v1/chat` (non-streaming) and `/v1/stream` (SSE streaming)
- **Health Checks**: `/live` (always 200) and `/ready` (200 when config loaded)
- **CORS Support**: Configurable CORS with allowlist (disabled by default)
- **Graceful Shutdown**: SIGTERM/SIGINT handling with connection draining
- **Request Size Limits**: Configurable maximum request size (default 256KB)
- **SSE Streaming**: Server-Sent Events with heartbeat and proper headers
- **Error Handling**: Consistent error responses with proper HTTP status codes

## Endpoints

### Health Endpoints

- `GET /live` - Liveness probe (always returns 200)
- `GET /ready` - Readiness probe (returns 200 when configuration is loaded)

### API Endpoints

- `POST /v1/chat` - Non-streaming chat completion
- `POST /v1/stream` - Streaming chat completion with Server-Sent Events
- `GET /metrics` - Prometheus metrics (placeholder, implemented in task 10.1)

## Configuration

```go
type Config struct {
    Port              string        // HTTP server port
    ReadTimeout       time.Duration // Request read timeout
    WriteTimeout      time.Duration // Response write timeout  
    IdleTimeout       time.Duration // Connection idle timeout
    ShutdownTimeout   time.Duration // Graceful shutdown timeout
    MaxRequestSize    int64         // Maximum request body size
    HeartbeatInterval time.Duration // SSE heartbeat interval
    CORS              CORSConfig    // CORS configuration
}
```

### CORS Configuration

```go
type CORSConfig struct {
    Enabled      bool     // Enable CORS (disabled by default)
    AllowOrigins []string // Allowed origins
    AllowHeaders []string // Allowed headers
    AllowMethods []string // Allowed methods
}
```

## Usage

### Basic Server

```go
package main

import (
    "github.com/example/go-ai-sdk/internal/gateway"
)

func main() {
    config := gateway.DefaultConfig()
    config.Port = "8080"
    
    server := gateway.NewServer(config, nil)
    
    if err := gateway.RunWithGracefulShutdown(server, nil); err != nil {
        log.Fatal(err)
    }
}
```

### With Custom Configuration

```go
config := gateway.DefaultConfig()
config.Port = "3000"
config.CORS.Enabled = true
config.CORS.AllowOrigins = []string{"https://myapp.com"}
config.MaxRequestSize = 512 * 1024 // 512KB

server := gateway.NewServer(config, logger)
```

## Environment Variables

The server respects the following environment variables:

- `PORT` - Override the configured port (PaaS compatibility)

## Request/Response Format

### Chat Request

```json
{
  "messages": [
    {
      "role": "user",
      "content": [{"type": "text", "data": "Hello"}]
    }
  ],
  "model": "openai:gpt-4o-mini",
  "max_tokens": 1000,
  "temperature": 0.7,
  "tools": [],
  "stream": false
}
```

### Chat Response

```json
{
  "id": "resp_123",
  "model": "openai:gpt-4o-mini",
  "messages": [
    {
      "role": "assistant", 
      "content": [{"type": "text", "data": "Hello! How can I help you?"}]
    }
  ],
  "usage": {
    "prompt_tokens": 10,
    "completion_tokens": 8,
    "total_tokens": 18
  },
  "cost": {
    "usd": 0.0001
  }
}
```

### Streaming Events (SSE)

```
event: token
data: {"delta":"Hello","request_id":"req_123","seq":1,"model":"openai:gpt-4o-mini"}

event: tool_call
data: {"id":"tc_1","name":"search","args":{"query":"weather"}}

event: tool_result  
data: {"id":"tc_1","result":{"temperature":"72F"}}

event: error
data: {"code":"rate_limited","message":"Rate limit exceeded","retry_after_ms":1200}

event: done
data: {"usage":{"prompt_tokens":123,"completion_tokens":456},"cost_usd":0.002}
```

## Error Handling

The server returns consistent error responses:

```json
{
  "code": "invalid_params",
  "message": "Invalid request format",
  "request_id": "req_123",
  "temporary": false
}
```

### Error Code Mapping

- `400` → `invalid_params` (malformed request)
- `401` → `auth_failed` (authentication failure)
- `403` → `policy_violation` (quota/budget exceeded)
- `408` → `timeout` (request timeout)
- `413` → `request_too_large` (payload too large)
- `429` → `rate_limited` (rate limit exceeded)
- `5xx` → `provider_unavailable` (upstream errors)

## PaaS Deployment

The server is designed for easy PaaS deployment:

### Headers for Proxy Compatibility

```
Cache-Control: no-cache, no-transform
X-Accel-Buffering: no
Connection: keep-alive
Transfer-Encoding: chunked
```

### Health Check Configuration

- **Liveness**: `GET /live` (always 200)
- **Readiness**: `GET /ready` (200 when ready, 503 when not)

### Resource Limits

- Default 30s request timeout
- 256KB input size limit  
- 1MB output buffer for non-streaming
- SSE heartbeats every 20 seconds
- Graceful shutdown with 30s timeout

## Testing

Run the test suite:

```bash
go test ./internal/gateway -v
```

The tests cover:
- Server initialization
- Health endpoints
- CORS middleware
- Error handling
- Request parsing
- Graceful shutdown
- Request size limits

## Next Steps

This implementation completes task 8.1. The following tasks will add:

- **8.2**: Authentication and multi-tenancy (HMAC/JWT)
- **8.3**: Request/response middleware and logging
- **10.1**: Prometheus metrics endpoint
- **11.1**: Security and secret management