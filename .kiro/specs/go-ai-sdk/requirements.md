# Requirements Document

## Introduction

This project aims to create a Go-first alternative to the Vercel AI SDK, providing a unified, streaming-first, multi-provider LLM API with typed tool-calling, routing/fallbacks, retries, and observability. The system consists of two main components: a Go SDK library that applications can import directly, and an optional self-hosted gateway that centralizes key management, quotas, caching, and audit capabilities.

The MVP focuses on core functionality including multiple provider support, streaming capabilities, tool calling, structured outputs, routing with fallbacks, observability, and an evaluation harness. Advanced features like React hooks, fine-tuned model hosting, embeddings, and RAG components are explicitly out of scope for the initial release.

## Requirements

### Requirement 1: Multi-Provider Support

**User Story:** As a Go developer, I want to use multiple LLM providers through a unified interface, so that I can easily switch between providers or implement fallback strategies without changing my application code.

#### Acceptance Criteria

1. WHEN the SDK is initialized THEN it SHALL support OpenAI, Anthropic, Cohere, AWS Bedrock, and Ollama providers
2. WHEN a provider is implemented THEN it SHALL conform to a common Provider interface with Chat, Stream, Tools, and Cost methods
3. WHEN all adapters are tested THEN they SHALL pass a conformance test suite with golden prompts, error handling, and tool call validation
4. WHEN provider capabilities differ THEN the adapter SHALL expose a Capabilities struct indicating support for Tools, JSONMode, Vision, ParallelToolCalls, and StreamGranularity

### Requirement 2: Streaming-First Architecture

**User Story:** As a developer building real-time applications, I want token-level streaming from LLM providers, so that I can provide responsive user experiences with immediate feedback.

#### Acceptance Criteria

1. WHEN a streaming request is made THEN tokens SHALL be streamed from provider to SDK to caller with minimal buffering
2. WHEN the gateway is used THEN it SHALL emit Server-Sent Events (SSE) for streaming responses
3. WHEN backpressure occurs THEN the system SHALL use bounded channels to prevent memory overflow
4. WHEN streaming THEN the system SHALL provide heartbeat every 20 seconds and server idle timeout SHALL be at least 120 seconds
5. WHEN first token latency is measured THEN it SHALL target ≤ 300ms (provider permitting) with timestamps at socket flush to exclude client render time
6. WHEN latency metrics are collected THEN both first_byte_ms and first_token_ms SHALL be exposed
7. WHEN partial JSON is received THEN the parser SHALL handle incomplete responses gracefully
8. WHEN a client cancels a request THEN the provider call SHALL be aborted immediately

### Requirement 3: Typed Tool Calling

**User Story:** As a developer integrating AI tools, I want to define tools as Go structs with automatic JSON Schema generation, so that I can safely handle tool arguments with compile-time type safety.

#### Acceptance Criteria

1. WHEN tools are defined THEN they SHALL be represented as Go structs or interfaces
2. WHEN a tool is registered THEN JSON Schema SHALL be automatically derived from the Go type
3. WHEN tool arguments are received THEN they SHALL be safely decoded into typed Go values
4. WHEN providers support tools THEN tool calls SHALL appear as events in the stream
5. WHEN tool calls are made THEN the SDK SHALL provide helpers to dispatch to local handlers executing in the application process
6. WHEN tool arguments or results exceed 64KB THEN a deterministic error SHALL be returned
7. WHEN tool calls are made THEN the maximum number of tools per turn SHALL be limited (e.g., 8) to prevent fan-out storms
8. WHEN using OpenAI or Anthropic THEN tool calling SHALL work end-to-end with proper validation

### Requirement 4: Structured Output Validation

**User Story:** As a developer requiring specific output formats, I want to validate model outputs against Go types, so that I can ensure data consistency and handle validation failures gracefully.

#### Acceptance Criteria

1. WHEN structured output is requested THEN the system SHALL support strict JSON mode (no extraneous tokens) and best-effort mode with per-request json_mode flag
2. WHEN validation fails THEN the router SHALL retry with system hints or fallback to another model
3. WHEN validation fails THEN a validation_failed event SHALL be emitted with machine-readable schema path
4. WHEN using structured outputs THEN the system SHALL provide type-safe deserialization of valid responses

### Requirement 5: Intelligent Routing and Fallbacks

**User Story:** As a system administrator, I want policy-driven routing with automatic retries and fallbacks, so that I can ensure high availability and cost optimization across multiple providers.

#### Acceptance Criteria

1. WHEN routing policies are defined THEN they SHALL support model lists, budgets, and SLA requirements
2. WHEN a provider returns 429, 5xx, or timeout errors THEN the system SHALL retry with defined retry budget (max attempts, base backoff, jitter percentage)
3. WHEN budget limits or p95 latency thresholds are breached THEN the system SHALL fallback to the next configured model
4. WHEN policy violations occur THEN a policy_violation error code SHALL be returned when budget/cost/p95 guardrails block an action
5. WHEN routing decisions are made THEN the chosen route and reason SHALL be recorded for observability
6. WHEN multiple routing strategies exist THEN policies SHALL support different strategies for different use cases (e.g., json_strict mode)

### Requirement 6: Comprehensive Observability

**User Story:** As a DevOps engineer, I want detailed metrics and tracing for all LLM interactions, so that I can monitor performance, costs, and system health effectively.

#### Acceptance Criteria

1. WHEN requests are processed THEN the system SHALL record per-request latency, token counts, estimated costs, errors, and provider choices
2. WHEN metrics are exported THEN they SHALL be available in Prometheus format with appropriate labels
3. WHEN tracing is enabled THEN spans SHALL be exported using OpenTelemetry standards with request_id and route_id on every span/log
4. WHEN cost accounting is performed THEN adapter-specific pricing tables SHALL be used with version tracking
5. WHEN logs are generated THEN they SHALL include structured data for analysis while redacting sensitive information
6. WHEN capability downgrades occur THEN they SHALL be logged (e.g., tools disabled → "cap:tools=false")

### Requirement 7: Evaluation and Testing Framework

**User Story:** As a developer maintaining AI integrations, I want a comprehensive testing framework, so that I can validate provider behavior and regression test my prompts and tools.

#### Acceptance Criteria

1. WHEN evaluation tests are run THEN they SHALL support table-driven tests with golden outputs and tolerances
2. WHEN tests execute THEN they SHALL run against all adapters and the gateway
3. WHEN test results are generated THEN diff reports SHALL highlight changes from expected outputs
4. WHEN CI is configured THEN example pipelines SHALL be provided for automated testing
5. WHEN conformance is tested THEN all adapters SHALL pass identical test suites

### Requirement 8: Optional Gateway Service

**User Story:** As an organization managing multiple AI applications, I want a centralized gateway for key management, quotas, and audit trails, so that I can maintain security and governance at scale.

#### Acceptance Criteria

1. WHEN the gateway is deployed THEN it SHALL provide REST endpoints at /v1/chat and /v1/stream (tools execute in applications via stream events)
2. WHEN multi-tenancy is required THEN the gateway SHALL support per-organization API keys and quotas
3. WHEN server requests are authenticated THEN HMAC signing SHALL be used with clock-skew tolerance of ±2 minutes
4. WHEN browser clients authenticate THEN short-lived JWT tokens (exp ≤ 10 minutes) SHALL be used, with HMAC reserved for server-only communication
5. WHEN duplicate requests occur THEN idempotency key headers SHALL be supported with per-tenant scope and 1-hour TTL, returning prior response body for duplicates
6. WHEN rate limiting is applied THEN per-tenant quotas SHALL be enforced
7. WHEN audit trails are needed THEN JSON logs SHALL capture request metadata without exposing sensitive prompt content
8. WHEN the gateway starts THEN it SHALL be deployable as a single static binary

### Requirement 9: Intelligent Caching

**User Story:** As a cost-conscious developer, I want deterministic caching for identical requests, so that I can reduce API costs and improve response times for repeated queries.

#### Acceptance Criteria

1. WHEN identical non-streaming calls are made THEN responses SHALL be cached using complete request hashing (provider, model, messages, params, tool schemas, policy version, capability flags) with per-tenant scope
2. WHEN caching is configured THEN pluggable storage backends SHALL be supported (memory/Redis)
3. WHEN cache entries expire THEN configurable TTL values SHALL be respected
4. WHEN cache performance is monitored THEN cache-hit metrics SHALL be available
5. WHEN caching is not desired THEN requests SHALL support opt-out mechanisms
6. WHEN duplicate identical requests are in-flight THEN they SHALL be deduplicated while one is running

### Requirement 10: Secure Configuration Management

**User Story:** As a security-conscious operator, I want secure handling of API keys and configuration, so that sensitive credentials are never exposed in logs or unauthorized contexts.

#### Acceptance Criteria

1. WHEN the SDK loads configuration THEN provider keys SHALL be loaded via environment variables or secure config files
2. WHEN the gateway manages secrets THEN per-tenant key vaults SHALL be supported
3. WHEN configuration changes THEN hot-reload SHALL be supported for pricing tables and routing policies
4. WHEN logging occurs THEN secrets SHALL never be logged in plain text
5. WHEN PII is processed THEN it SHALL be redacted from logs and audit trails
6. WHEN prompt bodies are logged THEN they SHALL NOT be stored by default (hash + metadata only) unless log_prompts=true
##
# Requirement 11: Error Model & Contracts

**User Story:** As an integrator, I want consistent, typed errors across providers, so that I can handle failures predictably regardless of which provider is being used.

#### Acceptance Criteria

1. WHEN errors occur THEN the SDK and gateway SHALL return normalized errors with structure {code, message, data} using stable code values
2. WHEN error codes are defined THEN they SHALL include: invalid_params, auth_failed, rate_limited, provider_unavailable, timeout, validation_failed, policy_violation, budget_exceeded, request_too_large
3. WHEN errors are retryable THEN data.retry_after_ms SHALL be present in the error response
4. WHEN streaming errors occur THEN they SHALL be sent as SSE event:error followed by stream close

### Requirement 12: Timeouts, Limits, and Concurrency

**User Story:** As an SRE, I need predictable resource usage and clear operational boundaries, so that I can deploy the system safely in production environments.

#### Acceptance Criteria

1. WHEN requests are made THEN the default timeout SHALL be 30 seconds and be configurable per call
2. WHEN input size limits are enforced THEN maximum input size SHALL be 256KB and maximum output buffer SHALL be 1MB for non-streaming
3. WHEN concurrency is managed THEN bounded goroutines SHALL be used with 1 stream = 1 goroutine + bounded queue (configurable size)
4. WHEN the gateway is deployed THEN it SHALL expose /live and /ready endpoints where ready is only true when config is loaded

### Requirement 13: Pricing & Cost Accounting

**User Story:** As a finance lead, I want accurate cost signals and transparent pricing information, so that I can track and optimize AI spending across the organization.

#### Acceptance Criteria

1. WHEN adapters are implemented THEN each SHALL expose a versioned pricing table and SDK SHALL tag metrics with pricing_version
2. WHEN token usage is available THEN actual provider usage SHALL be marked estimated=false, otherwise estimates SHALL use documented tokenizer with estimated=true
3. WHEN currency handling is required THEN USD SHALL be assumed with non-USD providers converted via daily rate file (gateway)
4. WHEN cost calculations are performed THEN they SHALL be based on actual or estimated token counts using provider-specific pricing

### Requirement 14: Capability Matrix & Degradation

**User Story:** As a developer, I want to know what capabilities are available per model and handle graceful degradation, so that my application can adapt to different provider limitations.

#### Acceptance Criteria

1. WHEN adapters are implemented THEN they SHALL publish Capabilities struct with tools, json_mode, vision, parallel_calls, max_tokens
2. WHEN routing occurs THEN the router SHALL automatically degrade capabilities (e.g., disable tools) if target model lacks capability
3. WHEN capability downgrades happen THEN a capability_downgrade event SHALL be emitted
4. WHEN capabilities are queried THEN the current model's capabilities SHALL be accessible to the application

### Requirement 15: Security & Privacy

**User Story:** As a security engineer, I need safe defaults and comprehensive privacy protection, so that sensitive data is never exposed in logs or unauthorized contexts.

#### Acceptance Criteria

1. WHEN secrets are processed THEN they SHALL never be logged and outputs SHALL be redacted for common patterns (Bearer tokens, emails) with counters only
2. WHEN the gateway enforces limits THEN it SHALL support per-tenant rate limits, daily quotas, and maximum concurrent streams per tenant (default 200) returning 429 with Retry-After on exceed
3. WHEN caching sensitive data THEN optional encryption-at-rest SHALL be supported for cached responses
4. WHEN PII patterns are detected THEN they SHALL be automatically redacted from logs and metrics

### Requirement 16: Browser Client & CORS

**User Story:** As a frontend developer, I want to integrate AI capabilities directly from the browser, so that I can build responsive client-side AI features.

#### Acceptance Criteria

1. WHEN browser integration is needed THEN a TypeScript client SHALL be provided for /v1/stream (SSE) with onToken/onToolCall/onDone callbacks
2. WHEN CORS is required THEN the gateway SHALL support CORS allowlist configuration with default disabled
3. WHEN browser clients authenticate THEN they SHALL use short-lived JWTs (exp ≤ 10 minutes) with HMAC reserved for server→gateway communication only
4. WHEN streaming from browsers THEN the client SHALL handle connection drops and reconnection gracefully

### Requirement 17: Evaluation & Conformance

**User Story:** As a maintainer, I want to catch provider API drift and regressions automatically, so that the system remains reliable as providers evolve their APIs.

#### Acceptance Criteria

1. WHEN conformance testing is performed THEN a test suite SHALL cover prompts, tool round-trip, error mapping, and streaming stability (burst, cancel, backpressure)
2. WHEN provider changes occur THEN nightly jobs SHALL run conformance against live providers and flag regressions
3. WHEN new adapters are added THEN they SHALL pass the complete conformance suite before integration
4. WHEN performance is tested THEN the suite SHALL validate first token ≤ 300ms and p95 ≤ 1.5s targets

### Requirement 18: Versioning & Compatibility

**User Story:** As an adopter, I want predictable upgrades and clear compatibility guarantees, so that I can plan updates without fear of breaking changes.

#### Acceptance Criteria

1. WHEN versions are released THEN semantic versioning SHALL be used with breaking SDK changes requiring new vX module path
2. WHEN policy files are updated THEN schemas SHALL be backwards-compatible for one minor version
3. WHEN invalid schemas are encountered THEN the gateway SHALL refuse them with clear error messages
4. WHEN compatibility is maintained THEN existing applications SHALL continue working across patch and minor updates

## Technical Specifications

### SSE Wire Format

The streaming endpoint SHALL use the following standardized Server-Sent Events format:

```
event: token
data: {"delta":"Hello","request_id":"req_123","seq":1,"model":"openai:gpt-4o-mini"}

event: tool_call
data: {"id":"tc_1","name":"search","args":{"query":"weather"}}

event: tool_result
data: {"id":"tc_1","result":{"temperature":"72F","condition":"sunny"}}

event: validation_failed
data: {"path":"$.items[2].id","reason":"type_mismatch","schema_error":"expected string"}

event: error
data: {"code":"rate_limited","message":"Rate limit exceeded","retry_after_ms":1200}

event: done
data: {"usage":{"prompt_tokens":123,"completion_tokens":456},"cost_usd":0.002}
```

All events MUST include `request_id` for correlation. Token events MUST include `seq` for ordering and `model` for provider tracking.

Clients SHOULD send `X-Event-Stream-Version: 1` header for future compatibility. The gateway SHALL include this header in responses to indicate supported event format version.

SSE responses MUST include proxy-friendly headers to prevent buffering:
```
Cache-Control: no-cache, no-transform
X-Accel-Buffering: no
Connection: keep-alive
Transfer-Encoding: chunked
```

### HTTP Status Code Mapping

The system SHALL use consistent HTTP status codes across all endpoints:

- `400` → `invalid_params` (malformed request, invalid parameters)
- `401` → `auth_failed` (missing or invalid authentication)
- `403` → `policy_violation` (quota exceeded, budget limits)
- `408` → `timeout` (request timeout exceeded)
- `413` → `request_too_large` (payload size limits exceeded)
- `429` → `rate_limited` (rate limit exceeded, includes Retry-After header)
- `5xx` → `provider_unavailable` (upstream provider errors)

### Cache Key Specification

Cache keys MUST include all request parameters that affect the response:

```
cache_key = hash(
  provider,
  model, 
  messages,
  parameters (temperature, top_p, max_tokens, response_format, json_mode, etc),
  tool_schemas_hash,
  policy_version,
  policy_digest,
  capability_flags,
  tenant_id  // REQUIRED: always present, never optional
)
```

Only non-streaming responses SHALL be cached. Streaming responses are too variable for effective caching.

### AWS Bedrock Adapter Requirements

Bedrock adapters MUST handle:
- Region selection and configuration
- Model-vendor specific pricing tables (Claude vs Llama vs Titan)
- Optional AWS STS role assumption for cross-account access
- Model availability per region validation

### Deployment Health Checks

PaaS deployments SHALL configure:
- SSE heartbeat every 20 seconds
- Server idle timeout ≥ 40 seconds  
- PaaS idle timeout (if configurable) ≥ 120 seconds
- Health endpoints: `/live` (always 200), `/ready` (200 when config loaded)