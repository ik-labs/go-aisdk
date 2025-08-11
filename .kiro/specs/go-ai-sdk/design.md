# Design Document

## Overview

The Go AI SDK is designed as a streaming-first, multi-provider LLM library with an optional centralized gateway. The architecture prioritizes simplicity, performance, and operational safety while providing a unified interface across different AI providers.

The system consists of two main components:
1. **SDK Library**: A Go package that applications import directly for LLM interactions
2. **Gateway Service**: An optional HTTP service that centralizes provider management, caching, and observability

The design emphasizes PaaS-friendly deployment with a single binary approach, avoiding complex infrastructure dependencies for the MVP.

## Architecture

### High-Level Architecture

```mermaid
graph TB
    subgraph "Client Applications"
        App1[Go App 1]
        App2[Go App 2] 
        Browser[Browser Client]
    end
    
    subgraph "Go AI SDK"
        SDK[SDK Library]
        Router[Router]
        Adapters[Provider Adapters]
    end
    
    subgraph "Gateway (Optional)"
        HTTP[HTTP/SSE Server]
        Cache[Response Cache]
        Auth[Auth: HMAC Server, JWT Browser]
        Metrics[Metrics/Observability]
    end
    
    subgraph "AI Providers"
        OpenAI[OpenAI API]
        Anthropic[Anthropic API]
        Cohere[Cohere API]
        Bedrock[AWS Bedrock]
        Ollama[Ollama Local]
    end
    
    App1 --> SDK
    App2 --> SDK
    Browser --> HTTP
    
    SDK --> Router
    HTTP --> Router
    
    Router --> Adapters
    Adapters --> OpenAI
    Adapters --> Anthropic
    Adapters --> Cohere
    Adapters --> Bedrock
    Adapters --> Ollama
    
    HTTP --> Cache
    HTTP --> Auth
    HTTP --> Metrics
```

### Core Components

#### 1. Provider Interface
All AI providers implement a common interface that abstracts provider-specific details:

```go
type Provider interface {
    Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
    Stream(ctx context.Context, req ChatRequest) (Stream, error)
    Capabilities() Capabilities
    Cost(usage TokenUsage) CostEstimate
}

type Capabilities struct {
    Tools            bool
    JSONMode         bool
    Vision           bool
    ParallelToolCalls bool
    MaxTokens        int
    StreamGranularity string // "token" | "word" | "sentence"
}
```

#### 2. Streaming Architecture
The streaming system uses Go channels and context cancellation for backpressure and resource management:

```go
type Stream interface {
    Events() <-chan StreamEvent
    Close() error
}

type StreamEvent struct {
    Type      EventType // token, tool_call, tool_result, error, done
    Data      interface{}
    RequestID string
    Timestamp time.Time
}
```

#### 3. Router and Policy Engine
The router implements intelligent routing with fallback strategies:

```go
type Router struct {
    policies   map[string]Policy
    providers  map[string]Provider
    metrics    MetricsCollector
    evaluator  PolicyEvaluator
}

type Policy struct {
    Models       []string
    BudgetUSD    float64
    MaxLatencyMS int
    FallbackOn   []ErrorType
    RetryBudget  RetryConfig
}
```

## Components and Interfaces

### SDK Library Components

#### Provider Adapters
Each provider adapter translates between the common interface and provider-specific APIs:

- **OpenAI Adapter**: Handles OpenAI API format, tool calling, and streaming
- **Anthropic Adapter**: Manages Claude API specifics and message formatting  
- **Cohere Adapter**: Implements Cohere's chat and generation endpoints
- **AWS Bedrock Adapter**: Handles multiple models through Bedrock runtime
- **Ollama Adapter**: Manages local model interactions

#### Tool System
Type-safe tool calling with automatic schema generation:

```go
type Tool interface {
    Name() string
    Description() string
    Schema() *jsonschema.Schema
    Execute(ctx context.Context, args json.RawMessage) (interface{}, error)
}

type ToolRegistry struct {
    tools map[string]Tool
    mutex sync.RWMutex
}
```

#### Structured Output Validation
Schema-based validation with graceful degradation:

```go
type StructuredOutput[T any] struct {
    schema    *jsonschema.Schema
    validator *jsonschema.Validator
    strict    bool // strict JSON mode vs best-effort
}

func (s *StructuredOutput[T]) Validate(data []byte) (*T, error)
func (s *StructuredOutput[T]) ValidatePartial(data []byte) ValidationResult
```

### Gateway Service Components

#### HTTP/SSE Server
RESTful API with Server-Sent Events for streaming:

```
POST /v1/chat          # Non-streaming chat completion
POST /v1/stream        # Streaming chat with SSE (tools execute in apps via events)
GET  /live             # Liveness probe
GET  /ready            # Readiness probe  
GET  /metrics          # Prometheus metrics
```

#### Authentication & Authorization
Dual authentication system with HMAC for servers and JWT for browsers:

```go
type AuthMiddleware struct {
    hmacKey      []byte
    jwtSecret    []byte
    clockSkew    time.Duration // ±2 minutes
    tenantKeys   map[string]TenantConfig
    hmacVerifier *HMACVerifier
    jwtVerifier  *JWTVerifier
}

type TenantConfig struct {
    APIKeys    map[string]string // provider -> key
    RateLimit  RateLimitConfig
    DailyQuota QuotaConfig
}
```

#### Caching Layer
Deterministic caching with in-flight deduplication:

```go
type CacheManager struct {
    store     CacheStore // memory or Redis
    hasher    RequestHasher
    inflight  *singleflight.Group
    ttl       time.Duration
}

func (c *CacheManager) Get(ctx context.Context, req CacheableRequest) (*CachedResponse, error)
func (c *CacheManager) Set(ctx context.Context, req CacheableRequest, resp *Response) error
```

## Data Models

### Core Message Types

```go
type Message struct {
    Role      MessageRole `json:"role"`
    Content   []Content   `json:"content"`
    ToolCalls []ToolCall  `json:"tool_calls,omitempty"`
    Metadata  Metadata    `json:"metadata,omitempty"`
}

type Content struct {
    Type string      `json:"type"` // text, image, tool_result
    Data interface{} `json:"data"`
}

type ToolCall struct {
    ID        string          `json:"id"`
    Name      string          `json:"name"`
    Arguments json.RawMessage `json:"arguments"`
}
```

### Request/Response Models

```go
type ChatRequest struct {
    Messages    []Message         `json:"messages"`
    Model       string           `json:"model,omitempty"`
    Tools       []ToolDefinition `json:"tools,omitempty"`
    MaxTokens   int              `json:"max_tokens,omitempty"`
    Temperature float64          `json:"temperature,omitempty"`
    Stream      bool             `json:"stream,omitempty"`
    Metadata    RequestMetadata  `json:"metadata,omitempty"`
}

type ChatResponse struct {
    ID       string    `json:"id"`
    Model    string    `json:"model"`
    Messages []Message `json:"messages"`
    Usage    Usage     `json:"usage"`
    Cost     Cost      `json:"cost"`
    Metadata ResponseMetadata `json:"metadata"`
}
```

### Error Model

```go
type APIError struct {
    Code      ErrorCode   `json:"code"`
    Message   string      `json:"message"`
    Data      ErrorData   `json:"data,omitempty"`
    RequestID string      `json:"request_id"`
    Temporary bool        `json:"temporary"`
}

type ErrorCode string

const (
    ErrInvalidParams     ErrorCode = "invalid_params"
    ErrAuthFailed       ErrorCode = "auth_failed"
    ErrRateLimited      ErrorCode = "rate_limited"
    ErrProviderUnavailable ErrorCode = "provider_unavailable"
    ErrTimeout          ErrorCode = "timeout"
    ErrValidationFailed ErrorCode = "validation_failed"
    ErrPolicyViolation  ErrorCode = "policy_violation"
    ErrBudgetExceeded   ErrorCode = "budget_exceeded"
    ErrRequestTooLarge  ErrorCode = "request_too_large"
)
```

## Error Handling

### Error Classification and Recovery

The system implements a comprehensive error handling strategy with automatic retries and fallbacks:

1. **Transient Errors**: Network timeouts, rate limits, temporary provider issues
   - Automatic retry with exponential backoff
   - Jitter to prevent thundering herd
   - Circuit breaker pattern for provider health

2. **Permanent Errors**: Authentication failures, invalid requests, quota exceeded
   - Immediate failure with clear error messages
   - No retry attempts
   - Detailed error context for debugging

3. **Policy Violations**: Budget exceeded, latency thresholds breached
   - Fallback to alternative providers
   - Policy violation events for monitoring
   - Cost and performance tracking

### Retry Configuration

```go
type RetryConfig struct {
    MaxAttempts   int           `yaml:"max_attempts"`
    BaseDelay     time.Duration `yaml:"base_delay"`
    MaxDelay      time.Duration `yaml:"max_delay"`
    JitterPercent float64       `yaml:"jitter_percent"`
    Backoff       BackoffType   `yaml:"backoff"` // exponential, linear, fixed
}
```

## Testing Strategy

### Conformance Testing
Each provider adapter must pass a comprehensive conformance suite:

```go
type ConformanceTest struct {
    Name        string
    Request     ChatRequest
    Golden      GoldenResponse
    Tolerances  ValidationTolerance
    Timeout     time.Duration
}

type GoldenResponse struct {
    ExpectedTokens    int
    ExpectedCost      CostRange
    ExpectedLatency   time.Duration
    RequiredEvents    []EventType
    ContentValidation ContentValidator
}
```

### Integration Testing
End-to-end tests validate the complete request flow:

1. **Provider Integration**: Live API tests with real providers
2. **Streaming Stability**: Burst testing, cancellation, backpressure
3. **Tool Round-trip**: Schema generation, argument validation, execution
4. **Error Mapping**: Provider-specific error translation
5. **Performance**: Latency, throughput, memory usage benchmarks

### Evaluation Harness
Table-driven evaluation with golden outputs:

```go
type EvaluationSuite struct {
    Tests []EvaluationTest `yaml:"tests"`
}

type EvaluationTest struct {
    Name        string          `yaml:"name"`
    Prompt      string          `yaml:"prompt"`
    Model       string          `yaml:"model"`
    Expected    ExpectedOutput  `yaml:"expected"`
    Tolerances  Tolerances      `yaml:"tolerances"`
    Budget      BudgetLimits    `yaml:"budget"`
}
```

## Deployment Architecture

### PaaS-Friendly Design

The gateway is designed for simple PaaS deployment without complex infrastructure:

**Repository Structure:**
```
.
├── cmd/gateway/main.go        # Gateway binary entry point
├── internal/
│   ├── adapters/             # Provider implementations
│   ├── router/               # Routing and policy engine
│   ├── cache/                # Caching layer
│   ├── auth/                 # Authentication middleware
│   └── metrics/              # Observability
├── configs/
│   ├── routing.yaml          # Default routing policies
│   └── pricing.json          # Provider pricing tables
├── .env.example              # Environment variable template
├── Procfile                  # PaaS process definition
└── Dockerfile                # Optional containerization
```

**Environment Configuration:**
- `PORT`: HTTP server port (set by PaaS)
- `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, etc.: Provider credentials
- `GATEWAY_HMAC_KEY`: Request signing key
- `ROUTING_FILE`: Path to routing configuration
- `PRICING_FILE`: Path to pricing tables
- `LOG_LEVEL`: Logging verbosity

**Resource Limits:**
- Default 30s request timeout
- 256KB input size limit
- 1MB output buffer for non-streaming
- Bounded goroutines with configurable queue sizes
- SSE heartbeats every 20 seconds

### Observability Integration

**Metrics (Prometheus format):**
- `llm_requests_total{provider,model,route}`
- `llm_errors_total{code,provider}`
- `llm_latency_seconds{provider,model}`
- `llm_tokens_total{role,provider}`
- `llm_cost_usd{provider,model}`
- `llm_cache_hits_total{tenant}`
- `llm_active_streams{tenant}`
- `queue_depth`

**Tracing (OpenTelemetry):**
- Request spans with `request_id` and `route_id`
- Provider call spans with latency and token metrics
- Tool execution spans with argument validation
- Policy evaluation spans with decision context

**Structured Logging:**
- JSON format with consistent field names
- Request correlation IDs
- PII redaction for sensitive data
- Capability downgrade notifications
- Cost and usage tracking

This design provides a solid foundation for building a production-ready AI SDK that can scale from simple single-instance deployments to more complex multi-tenant scenarios while maintaining operational simplicity and developer ergonomics.