# Authentication and Multi-Tenancy

The Go AI SDK Gateway provides comprehensive authentication and multi-tenancy support with dual authentication schemes, rate limiting, idempotency, and tenant isolation.

## Features

- **Dual Authentication**: HMAC-SHA256 for server-to-server, JWT for browser clients
- **Multi-Tenancy**: Per-tenant configuration, rate limits, and quotas
- **Rate Limiting**: Configurable request rates and concurrent stream limits
- **Idempotency**: Request deduplication with 1-hour TTL
- **Security**: Clock skew tolerance, PII redaction, secure defaults

## Authentication Schemes

### HMAC-SHA256 (Server-to-Server)

HMAC authentication is designed for server-to-server communication with strong security guarantees:

- **Clock Skew Tolerance**: ±2 minutes as per requirements
- **Request Signing**: METHOD + PATH + TIMESTAMP + BODY_HASH
- **Tamper Detection**: Any modification to request invalidates signature
- **Replay Protection**: Timestamp validation prevents replay attacks

#### Request Format

```
Authorization: HMAC-SHA256 AccessKey=<access_key>, Signature=<signature>
X-Timestamp: <unix_timestamp>
Content-Type: application/json

<request_body>
```

#### Signature Calculation

```
canonical_string = METHOD + "\n" + PATH + "\n" + TIMESTAMP + "\n" + SHA256(BODY)
signature = HMAC-SHA256(canonical_string, secret_key)
```

### JWT (Browser Clients)

JWT tokens are designed for browser clients with short expiration times:

- **Expiration**: 10 minutes maximum (as per requirements)
- **Scopes**: Optional scope-based access control
- **No Secrets**: HMAC secrets never sent to browsers
- **Standard Format**: RFC 7519 compliant JWT tokens

#### Token Format

```
Authorization: Bearer <jwt_token>
```

#### Token Structure

```json
{
  "header": {
    "alg": "HS256",
    "typ": "JWT"
  },
  "payload": {
    "tenant_id": "example-tenant",
    "scopes": ["read", "write"],
    "iat": 1692123456,
    "exp": 1692124056
  }
}
```

## Multi-Tenancy

### Tenant Configuration

```go
type TenantConfig struct {
    ID          string            // Unique tenant identifier
    Name        string            // Human-readable name
    APIKeys     map[string]string // Provider API keys
    RateLimit   RateLimitConfig   // Rate limiting settings
    DailyQuota  QuotaConfig       // Daily usage quotas
    Enabled     bool              // Enable/disable tenant
}
```

### Rate Limiting

Per-tenant rate limiting with token bucket algorithm:

```go
type RateLimitConfig struct {
    RequestsPerMinute int // Request rate limit
    ConcurrentStreams int // Max concurrent streams (default 200)
    BurstSize        int // Token bucket burst size
}
```

### Daily Quotas

```go
type QuotaConfig struct {
    MaxRequests int     // Maximum daily requests
    MaxTokens   int     // Maximum daily tokens
    MaxCostUSD  float64 // Maximum daily cost in USD
    ResetHour   int     // Hour of day for quota reset (0-23)
}
```

## Idempotency

Idempotency keys prevent duplicate processing of identical requests:

- **Scope**: Per-tenant (tenant_id:idempotency_key)
- **TTL**: 1 hour as per requirements
- **Validation**: Request body hash verification
- **Response**: Cached response returned with `X-Idempotency-Replay: true`

### Usage

```http
POST /v1/chat
Authorization: HMAC-SHA256 AccessKey=key, Signature=sig
X-Timestamp: 1692123456
X-Idempotency-Key: unique-operation-123
Content-Type: application/json

{"message": "Hello"}
```

### Key Validation

- Length: 1-255 characters
- Characters: Alphanumeric, hyphens, underscores only
- Format: `^[a-zA-Z0-9_-]+$`

## Rate Limiting

### Request Rate Limiting

Token bucket algorithm with configurable parameters:

- **Capacity**: Burst size (default 100)
- **Refill Rate**: Tokens per minute (default 1000)
- **Overflow**: 429 Too Many Requests with `Retry-After` header

### Concurrent Stream Limiting

Per-tenant concurrent stream tracking:

- **Default Limit**: 200 concurrent streams
- **Tracking**: Automatic acquisition/release
- **Overflow**: 429 Too Many Requests

### Response Headers

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 60
Content-Type: application/json

{
  "code": "rate_limited",
  "message": "Request rate limit exceeded",
  "data": {
    "retry_after_ms": 60000,
    "details": {
      "limit": 1000,
      "window": "1m"
    }
  }
}
```

## Security Features

### Clock Skew Tolerance

HMAC authentication allows ±2 minutes clock skew:

```go
const ClockSkewTolerance = 2 * time.Minute
```

### PII Redaction

Automatic redaction of sensitive patterns:

- Bearer tokens in logs
- Email addresses
- Phone numbers
- Custom patterns via configuration

### Secure Defaults

- Authentication enabled by default
- CORS disabled by default
- Secrets never logged
- Constant-time signature comparison

## Usage Examples

### Server-to-Server (HMAC)

```go
credentials := &auth.HMACCredentials{
    AccessKey: "server-key",
    SecretKey: "server-secret",
    TenantID:  "my-tenant",
}

// Sign request
err := auth.SignRequest(req, body, credentials)
```

### Browser Client (JWT)

```go
token, err := auth.GenerateToken("my-tenant", []string{"read"}, jwtSecret)

req.Header.Set("Authorization", "Bearer " + token)
```

### Middleware Integration

```go
authMiddleware := auth.NewAuthMiddleware(auth.AuthMiddlewareConfig{
    HMACSecretKey: "hmac-secret",
    JWTSecretKey:  "jwt-secret",
    TenantStore:   tenantStore,
    Logger:        logger,
})

// Protect endpoints
mux.HandleFunc("/v1/chat", authMiddleware.Authenticate(chatHandler))
mux.HandleFunc("/v1/stream", authMiddleware.StreamMiddleware(
    authMiddleware.Authenticate(streamHandler)))
```

## Configuration

### Environment Variables

```bash
# Gateway configuration
GATEWAY_HMAC_SECRET=your-hmac-secret-key
GATEWAY_JWT_SECRET=your-jwt-secret-key

# Provider API keys (per tenant)
OPENAI_API_KEY=sk-...
ANTHROPIC_API_KEY=sk-ant-...
```

### Default Configuration

```go
config := gateway.DefaultConfig()
config.Auth.Enabled = true
config.Auth.HMACSecretKey = "change-this-hmac-secret-in-production"
config.Auth.JWTSecretKey = "change-this-jwt-secret-in-production"
```

## Error Handling

### Error Codes

- `auth_failed`: Authentication failure
- `rate_limited`: Rate limit exceeded
- `invalid_params`: Invalid request parameters
- `policy_violation`: Tenant policy violation

### Error Response Format

```json
{
  "code": "auth_failed",
  "message": "Invalid HMAC signature",
  "request_id": "req_123",
  "temporary": false
}
```

## Testing

### Unit Tests

```bash
go test ./internal/auth -v
```

### Integration Tests

```bash
# Test HMAC authentication
go run examples/auth/hmac_client/main.go

# Test JWT authentication  
go run examples/auth/jwt_client/main.go
```

## Production Deployment

### Security Checklist

- [ ] Change default HMAC and JWT secrets
- [ ] Enable HTTPS/TLS
- [ ] Configure proper CORS origins
- [ ] Set up monitoring and alerting
- [ ] Implement log aggregation
- [ ] Configure rate limits per tenant
- [ ] Set up tenant quotas
- [ ] Enable PII redaction

### Monitoring

Key metrics to monitor:

- `auth_requests_total{type,result}`
- `auth_rate_limit_exceeded_total{tenant}`
- `auth_idempotency_hits_total{tenant}`
- `auth_token_expiry_seconds`

### Scaling Considerations

- Tenant store can be replaced with database backend
- Idempotency manager supports Redis for distributed deployments
- Rate limiter can be distributed across instances
- JWT tokens are stateless and scale horizontally

## Next Steps

Task 8.2 is now complete. The following tasks will add:

- **8.3**: Request/response middleware and structured logging
- **10.1**: Prometheus metrics collection
- **11.1**: Enhanced security and secret management