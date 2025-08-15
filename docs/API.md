# Go AI SDK HTTP API Documentation

This document provides comprehensive documentation for the Go AI SDK Gateway HTTP API endpoints.

## Base URL

```
https://your-gateway.com
```

## Authentication

The gateway supports two authentication methods:

### HMAC Authentication (Server-to-Server)
```http
Authorization: HMAC-SHA256 Credential=<access_key>, SignedHeaders=<headers>, Signature=<signature>
X-Timestamp: <unix_timestamp>
```

### JWT Authentication (Browser Clients)
```http
Authorization: Bearer <jwt_token>
```

JWT tokens have a maximum expiration of 10 minutes and must be obtained from your authentication service.

## Common Headers

### Request Headers
- `Content-Type: application/json` - Required for POST requests
- `X-Request-ID: <uuid>` - Optional request correlation ID
- `X-Event-Stream-Version: 1` - Required for streaming endpoints
- `Idempotency-Key: <key>` - Optional idempotency key (1-hour TTL)

### Response Headers
- `X-Request-ID: <uuid>` - Request correlation ID
- `X-Route-ID: <uuid>` - Routing decision ID
- `X-Provider: <provider>` - Selected provider
- `X-Model: <model>` - Selected model

## Endpoints

### POST /v1/chat

Non-streaming chat completion.

#### Request Body

```json
{
  "messages": [
    {
      "role": "user",
      "content": [
        {
          "type": "text",
          "data": "Hello, world!"
        }
      ]
    }
  ],
  "model": "gpt-4",
  "tools": [
    {
      "name": "weather",
      "description": "Get weather for a location",
      "schema": {
        "type": "object",
        "properties": {
          "location": {
            "type": "string",
            "description": "Location to get weather for"
          }
        },
        "required": ["location"]
      }
    }
  ],
  "max_tokens": 1000,
  "temperature": 0.7,
  "top_p": 1.0,
  "json_mode": false,
  "response_format": {
    "type": "json_object",
    "schema": {
      "type": "object",
      "properties": {
        "name": {"type": "string"},
        "age": {"type": "number"}
      }
    }
  },
  "timeout": "30s",
  "metadata": {
    "user_id": "user123",
    "session_id": "session456"
  }
}
```

#### Response

```json
{
  "id": "chatcmpl-123",
  "model": "gpt-4",
  "messages": [
    {
      "role": "assistant",
      "content": [
        {
          "type": "text",
          "data": "Hello! How can I help you today?"
        }
      ],
      "tool_calls": [
        {
          "id": "call_123",
          "name": "weather",
          "arguments": {
            "location": "San Francisco"
          }
        }
      ]
    }
  ],
  "usage": {
    "prompt_tokens": 10,
    "completion_tokens": 20,
    "total_tokens": 30
  },
  "cost": {
    "usd": 0.002,
    "estimated": false,
    "version": "2024-01"
  },
  "metadata": {
    "request_id": "req_123",
    "route_id": "route_456",
    "provider": "openai",
    "model": "gpt-4",
    "latency_ms": 250,
    "cached": false
  }
}
```

### POST /v1/stream

Streaming chat completion with Server-Sent Events.

#### Request Body

Same as `/v1/chat` with additional streaming parameters:

```json
{
  "messages": [...],
  "model": "gpt-4",
  "stream": true,
  "buffer_size": 1024
}
```

#### Response

Server-Sent Events stream with the following event types:

##### Token Event
```
event: token
data: {"delta":"Hello","request_id":"req_123","seq":1,"model":"gpt-4"}
```

##### Tool Call Event
```
event: tool_call
data: {"id":"call_123","name":"weather","args":{"location":"San Francisco"}}
```

##### Tool Result Event
```
event: tool_result
data: {"id":"call_123","result":{"temperature":"72°F","condition":"sunny"}}
```

##### Validation Failed Event
```
event: validation_failed
data: {"path":"$.name","reason":"type_mismatch","schema_error":"expected string, got number"}
```

##### Capability Downgrade Event
```
event: capability_downgrade
data: {"capability":"tools","reason":"model_unsupported","original":"gpt-4","downgraded":"gpt-3.5-turbo"}
```

##### Error Event
```
event: error
data: {"code":"rate_limited","message":"Rate limit exceeded","retry_after_ms":60000}
```

##### Done Event
```
event: done
data: {"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30},"cost":{"usd":0.002,"estimated":false,"version":"2024-01"}}
```

##### Heartbeat Event
```
event: heartbeat
data: {"timestamp":"2024-01-15T10:30:00Z","message":"keep-alive"}
```

#### Response Headers

```http
Content-Type: text/event-stream
Cache-Control: no-cache, no-transform
X-Accel-Buffering: no
Connection: keep-alive
Transfer-Encoding: chunked
X-Event-Stream-Version: 1
```

### GET /live

Liveness probe endpoint.

#### Response

```json
{
  "status": "ok",
  "timestamp": "2024-01-15T10:30:00Z"
}
```

**Status Code:** Always `200 OK`

### GET /ready

Readiness probe endpoint.

#### Response

```json
{
  "status": "ready",
  "timestamp": "2024-01-15T10:30:00Z",
  "checks": {
    "config_loaded": true,
    "providers_available": true,
    "cache_connected": true
  }
}
```

**Status Codes:**
- `200 OK` - Service is ready
- `503 Service Unavailable` - Service is not ready

### GET /metrics

Prometheus metrics endpoint.

#### Response

```
# HELP llm_requests_total Total number of LLM requests
# TYPE llm_requests_total counter
llm_requests_total{provider="openai",model="gpt-4",route="default"} 1234

# HELP llm_errors_total Total number of LLM errors
# TYPE llm_errors_total counter
llm_errors_total{code="rate_limited",provider="openai"} 56

# HELP llm_latency_seconds LLM request latency
# TYPE llm_latency_seconds histogram
llm_latency_seconds_bucket{provider="openai",model="gpt-4",le="0.1"} 100
llm_latency_seconds_bucket{provider="openai",model="gpt-4",le="0.5"} 500
llm_latency_seconds_bucket{provider="openai",model="gpt-4",le="1.0"} 800
llm_latency_seconds_bucket{provider="openai",model="gpt-4",le="+Inf"} 1000

# HELP llm_tokens_total Total number of tokens processed
# TYPE llm_tokens_total counter
llm_tokens_total{role="prompt",provider="openai"} 50000
llm_tokens_total{role="completion",provider="openai"} 30000

# HELP llm_cost_usd_total Total cost in USD
# TYPE llm_cost_usd_total counter
llm_cost_usd_total{provider="openai",model="gpt-4"} 12.34

# HELP llm_cache_hits_total Total cache hits
# TYPE llm_cache_hits_total counter
llm_cache_hits_total{tenant="tenant123"} 789

# HELP llm_active_streams Current number of active streams
# TYPE llm_active_streams gauge
llm_active_streams{tenant="tenant123"} 5

# HELP queue_depth Current queue depth
# TYPE queue_depth gauge
queue_depth 10
```

## Error Responses

All endpoints return structured errors in the following format:

```json
{
  "code": "error_code",
  "message": "Human readable error message",
  "data": {
    "retry_after_ms": 60000,
    "budget_usd": 0.10,
    "schema_path": "$.name"
  },
  "request_id": "req_123",
  "temporary": true
}
```

### Error Codes

| Code | HTTP Status | Description | Retry |
|------|-------------|-------------|-------|
| `invalid_params` | 400 | Malformed request or invalid parameters | No |
| `auth_failed` | 401 | Missing or invalid authentication | No |
| `policy_violation` | 403 | Quota exceeded or budget limits | No |
| `timeout` | 408 | Request timeout exceeded | Yes |
| `request_too_large` | 413 | Payload size limits exceeded | No |
| `rate_limited` | 429 | Rate limit exceeded | Yes |
| `provider_unavailable` | 503 | Upstream provider errors | Yes |
| `validation_failed` | 400 | Structured output validation failed | No |
| `budget_exceeded` | 403 | Cost budget exceeded | No |

### Rate Limiting

Rate limited responses include a `Retry-After` header:

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 60
Content-Type: application/json

{
  "code": "rate_limited",
  "message": "Rate limit exceeded",
  "data": {
    "retry_after_ms": 60000,
    "limit": 100,
    "window": "1m"
  },
  "request_id": "req_123",
  "temporary": true
}
```

## Request/Response Examples

### Basic Chat

```bash
curl -X POST https://your-gateway.com/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -d '{
    "messages": [
      {
        "role": "user",
        "content": [{"type": "text", "data": "Hello!"}]
      }
    ],
    "model": "gpt-4",
    "max_tokens": 100
  }'
```

### Streaming Chat

```bash
curl -X POST https://your-gateway.com/v1/stream \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -H "X-Event-Stream-Version: 1" \
  -d '{
    "messages": [
      {
        "role": "user",
        "content": [{"type": "text", "data": "Tell me a story"}]
      }
    ],
    "model": "gpt-4",
    "stream": true
  }'
```

### Tool Calling

```bash
curl -X POST https://your-gateway.com/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -d '{
    "messages": [
      {
        "role": "user",
        "content": [{"type": "text", "data": "What is the weather in San Francisco?"}]
      }
    ],
    "model": "gpt-4",
    "tools": [
      {
        "name": "weather",
        "description": "Get weather for a location",
        "schema": {
          "type": "object",
          "properties": {
            "location": {"type": "string"}
          },
          "required": ["location"]
        }
      }
    ]
  }'
```

### Structured Output

```bash
curl -X POST https://your-gateway.com/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -d '{
    "messages": [
      {
        "role": "user",
        "content": [{"type": "text", "data": "Generate a person"}]
      }
    ],
    "model": "gpt-4",
    "json_mode": true,
    "response_format": {
      "type": "json_object",
      "schema": {
        "type": "object",
        "properties": {
          "name": {"type": "string"},
          "age": {"type": "number"}
        },
        "required": ["name", "age"]
      }
    }
  }'
```

## CORS Configuration

For browser clients, configure CORS in your gateway:

```yaml
cors:
  enabled: true
  allow_origins:
    - "https://your-app.com"
    - "http://localhost:3000"
  allow_headers:
    - "Content-Type"
    - "Authorization"
    - "X-Request-ID"
    - "X-Event-Stream-Version"
  allow_methods:
    - "GET"
    - "POST"
    - "OPTIONS"
  allow_credentials: true
  max_age: 86400
```

## Idempotency

Use idempotency keys to safely retry requests:

```bash
curl -X POST https://your-gateway.com/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -H "Idempotency-Key: unique-key-123" \
  -d '{...}'
```

Idempotency keys:
- Have a 1-hour TTL
- Are scoped per tenant
- Return the same response for duplicate requests
- Only apply to POST requests

## Monitoring and Observability

### Request Tracing

All requests include tracing headers for observability:

```http
X-Request-ID: req_123456789
X-Route-ID: route_987654321
X-Provider: openai
X-Model: gpt-4
```

### Metrics Labels

Prometheus metrics include labels for:
- `provider`: AI provider (openai, anthropic, etc.)
- `model`: Model name (gpt-4, claude-3-sonnet, etc.)
- `route`: Routing policy used
- `tenant`: Tenant identifier
- `code`: Error code for error metrics

### Health Monitoring

Monitor these endpoints for service health:
- `GET /live` - Always returns 200 if service is running
- `GET /ready` - Returns 200 only when service is fully operational
- `GET /metrics` - Prometheus metrics for detailed monitoring

## Rate Limits and Quotas

### Default Limits

- **Concurrent streams per tenant**: 200
- **Request size limit**: 256KB
- **Response buffer limit**: 1MB (non-streaming)
- **Request timeout**: 30 seconds (configurable)
- **Idempotency key TTL**: 1 hour

### Custom Limits

Limits can be configured per tenant in the gateway configuration:

```yaml
tenants:
  tenant123:
    rate_limit:
      requests_per_minute: 1000
      concurrent_streams: 500
    daily_quota:
      requests: 100000
      cost_usd: 100.00
```

## Security Considerations

### Authentication Best Practices

1. **Server-to-Server**: Use HMAC authentication with rotating keys
2. **Browser Clients**: Use short-lived JWT tokens (≤10 minutes)
3. **API Keys**: Never expose provider API keys to browsers
4. **CORS**: Use strict allowlist for browser origins

### Data Privacy

- Request bodies are not logged by default (hash + metadata only)
- PII patterns are automatically redacted from logs
- Bearer tokens and API keys are never logged
- Optional encryption-at-rest for cached responses

### Request Validation

- All inputs are validated against JSON schemas
- Request size limits prevent DoS attacks
- Timeout limits prevent resource exhaustion
- Rate limiting prevents abuse

This API documentation covers all gateway endpoints and provides practical examples for integration. For additional details, see the compatibility guide and migration examples.