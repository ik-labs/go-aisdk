# Implementation Plan

## Scope and Philosophy

This implementation focuses on server-side AI capabilities that matter most, avoiding 1:1 parity with Vercel AI SDK's React/frontend features. The goal is to provide excellent Go-native streaming, tools, routing, and observability while offering a minimal TypeScript client for browser integration.

**MVP Focus Areas:**
- ✅ Multi-provider streaming with unified interface
- ✅ Type-safe tool calling with Go structs → JSON Schema
- ✅ Structured outputs with validation and fallbacks  
- ✅ Policy-driven routing with cost/latency budgets
- ✅ Production observability (Prometheus + OpenTelemetry)
- ✅ Conformance testing across all providers

**Deferred to v1.1:**
- ⚠️ Dynamic tool discovery at runtime
- ⚠️ Parallel tool call execution
- ⚠️ Vision/multimodal capabilities
- ⚠️ Batch processing endpoints

**Explicitly Not Included:**
- ❌ React hooks (useChat, useCompletion) - replaced with tiny TS SSE client
- ❌ RSC streaming components - examples show integration patterns
- ❌ Provider-specific UI sugar - normalized behind Capabilities interface

- [x] 1. Project Foundation and Core Interfaces
  - Set up Go module structure with proper package organization
  - Define core Provider interface with Chat, Stream, Tools, and Cost methods
  - Create base types for Messages, Requests, Responses with proper JSON tags
  - Implement error model with sentinel errors and Is/As support for classification
  - Set up build configuration with static binary flags and embedded defaults
  - _Requirements: 1.1, 1.2, 11.1, 11.2, 18.1_

- [x] 2. Streaming Architecture Implementation
  - [x] 2.1 Implement core streaming types and interfaces
    - Create StreamEvent type with standardized SSE wire format (token, tool_call, tool_result, validation_failed, error, done)
    - Implement Stream interface with bounded channel and context cancellation
    - Add SSE event formatting with bufio.Writer and http.Flusher optimization
    - Include request_id, seq, and model fields on all events for correlation and ordering
    - Write unit tests for stream lifecycle and cancellation behavior
    - _Requirements: 2.1, 2.6, 2.7, 2.8, 12.3_

  - [x] 2.2 Build incremental JSON parser for streaming responses
    - Implement json.Decoder.Token() based parser for partial JSON chunks
    - Enforce safety limits:
      - maxDepth = 64, maxStringLen = 256 KiB, maxEventBytes = 1 MiB
      - Reject on breach with error code `json_too_large`
    - Chunking & buffers:
      - Reassemble across SSE frames via internal ring buffer
      - Use `sync.Pool` for buffers; do not leak pooled slices outside parse scope
    - Numeric & UTF-8 safety:
      - Bound numeric literal length (< 1 KiB); parse numbers as `json.Number`
      - Validate UTF-8 across chunk boundaries; reject invalid sequences with `json_malformed`
    - Back-pressure:
      - Yield to heartbeat events; avoid unbounded reads
    - Add zero-copy buffer management with sync.Pool for hot paths
    - Create validation for partial responses and overflow handling
    - Write fuzz tests for JSON parser edge cases and malformed input
    - Add property-based fuzz tests (deep nesting, split multi-byte chars, long numbers)
    - Add adversarial tests for limit enforcement & partial-frame boundary cases
    - _Requirements: 2.6, 12.2_
  - [x] 2.3 Add backpressure and resource management
    - Implement bounded goroutines with configurable queue sizes (1 stream = 1 goroutine)
    - Add overflow handling that drops oldest events and emits stream_overflow error
    - Create heartbeat mechanism for SSE with 20-second intervals
    - Write stress tests for concurrent streams and memory usage
    - _Requirements: 2.3, 2.4, 12.3_

- [-] 3. Provider Adapter Framework
  - [x] 3.1 Create adapter base types and conformance testing
    - Define Capabilities struct with tools, json_mode, vision, parallel_calls, max_tokens
    - Implement conformance test suite with golden prompts and error mapping validation
    - Create adapter registration system with capability discovery
    - Write base adapter tests that all providers must pass
    - _Requirements: 1.3, 1.4, 17.1, 17.3_

  - [x] 3.2 Implement OpenAI adapter with streaming and tools
    - Create OpenAI-specific message translation and API client
    - Implement streaming chat completions with proper SSE handling
    - Add tool calling support with JSON schema validation
    - Write integration tests against OpenAI API with rate limiting
    - _Requirements: 1.1, 3.6, 3.7_

  - [x] 3.3 Implement Anthropic adapter with Claude API support
    - Build Anthropic message format translation and streaming client
    - Add Claude-specific tool calling and structured output handling
    - Implement proper error mapping for Anthropic API responses
    - Create integration tests with Anthropic API endpoints
    - _Requirements: 1.1, 3.6, 3.7_

  - [ ] 3.4 Add core remaining provider adapters (Cohere, Bedrock, Ollama)
    - Implement Cohere adapter with HTTP-based chat endpoints
    - Create AWS Bedrock adapter supporting multiple models through runtime API
    - Build Ollama adapter for local model interactions
    - Ensure all adapters pass conformance test suite and expose proper Capabilities
    - _Requirements: 1.1, 1.3_

- [x] 4. Type-Safe Tool System
  - [x] 4.1 Implement tool registration and schema generation
    - Create Tool interface with Name, Description, Schema, Execute methods
    - Build automatic JSON schema generation from Go structs using reflection
    - Add ToolRegistry with thread-safe registration and lookup
    - Implement tool argument size limits (64KB) with deterministic errors
    - _Requirements: 3.1, 3.2, 3.6_

  - [x] 4.2 Build tool execution and validation framework
    - Create safe argument decoding into typed Go values
    - Implement sequential tool call dispatching with local handler execution (parallel calls deferred to v1.1)
    - Add tool result validation and size limiting (64KB args/results, max 8 tools per turn)
    - Write comprehensive tests for tool round-trip scenarios
    - _Requirements: 3.3, 3.5, 3.6, 3.7, 3.8_

- [x] 5. Structured Output Validation
  - [x] 5.1 Create generic structured output system
    - Implement WithStructured[T any] using Go generics for type safety
    - Build strict JSON mode vs best-effort validation modes
    - Add schema-based validation with machine-readable error paths
    - Create validation result types with detailed failure information
    - _Requirements: 4.1, 4.3_

  - [x] 5.2 Add validation retry and fallback logic
    - Implement validation failure handling with system hints for retry
    - Create validation_failed event emission with schema path details
    - Add integration with router for fallback on validation failures
    - Write tests for validation scenarios and error handling
    - _Requirements: 4.2, 4.3_

- [x] 6. Router and Policy Engine
  - [x] 6.1 Implement core routing logic
    - Create Router struct with policy evaluation and provider selection
    - Build Policy types supporting model lists, budgets, SLA requirements
    - Implement routing decision logic with capability-aware selection
    - Add route decision logging with request_id and route_id tracking
    - _Requirements: 5.1, 5.5, 6.3_

  - [x] 6.2 Add retry and fallback mechanisms
    - Implement exponential backoff with jitter using custom retry logic
    - Create RetryConfig with max attempts, base delay, and jitter percentage
    - Add fallback logic for 429, 5xx, timeout, and policy violations
    - Build circuit breaker pattern for provider health management
    - _Requirements: 5.2, 5.4, 11.3_

  - [x] 6.3 Implement capability degradation and policy violations
    - Create automatic capability downgrade (e.g., disable tools) for unsupported models
    - Add capability_downgrade event emission with clear reasoning
    - Implement policy_violation error codes for budget/latency guardrails
    - Write tests for routing scenarios and policy enforcement
    - _Requirements: 5.4, 14.2, 14.3_

- [x] 7. Cost Accounting and Pricing
  - [x] 7.1 Build pricing system with versioned tables
    - Create versioned pricing tables embedded with //go:embed
    - Implement cost calculation using actual vs estimated token counts
    - Add pricing_version tagging in metrics for cost tracking
    - Build currency handling assuming USD with conversion support
    - _Requirements: 13.1, 13.2, 13.3_

  - [x] 7.2 Implement token usage tracking and estimation
    - Add actual token usage reporting when available from providers
    - Create token estimation using documented tokenizers with estimated=true flag
    - Implement cost metrics collection with provider-specific calculations
    - Write tests for cost accounting accuracy and edge cases
    - _Requirements: 6.4, 13.2, 13.4_

- [-] 8. Gateway HTTP Service
  - [x] 8.1 Create HTTP server with REST endpoints
    - Implement HTTP server with /v1/chat and /v1/stream endpoints (tools execute in apps via stream events)
    - Add health check endpoints /live (always 200) and /ready (config loaded)
    - Create SSE streaming handler with X-Event-Stream-Version header and proper CORS support
    - Build graceful shutdown with SIGTERM handling and connection draining
    - _Requirements: 8.1, 8.8, 12.4_

  - [x] 8.2 Implement authentication and multi-tenancy
    - Create HMAC request signing for server-to-gateway communication with ±2 minute clock-skew tolerance
    - Add JWT authentication for browser clients with 10-minute expiration (HMAC secret never sent to browsers)
    - Implement idempotency key support with per-tenant scope and 1-hour TTL
    - Build rate limiting with per-tenant concurrent stream limits (default 200) and 429 responses with Retry-After headers
    - _Requirements: 8.2, 8.3, 8.4, 8.5, 8.6, 15.2_

  - [x] 8.3 Add request/response middleware and logging
    - Implement request correlation with request_id generation
    - Add structured JSON logging with PII redaction patterns
    - Create audit trail logging with hash + metadata (no prompt bodies by default)
    - Build middleware chain for auth, logging, metrics, and error handling
    - _Requirements: 8.6, 10.6, 15.1_

- [x] 9. Caching Layer
  - [x] 9.1 Implement deterministic caching with in-flight deduplication
    - Create CacheManager with pluggable storage backends (memory/Redis)
    - Implement complete request hashing including provider, model, messages, params, response_format, json_mode, tool schemas, policy version, policy digest, capability flags
    - Add singleflight integration for in-flight request deduplication
    - Build cache TTL management and eviction policies (non-streaming responses only)
    - _Requirements: 9.1, 9.2, 9.6_

  - [x] 9.2 Add cache performance monitoring and opt-out
    - Implement cache-hit metrics for monitoring and optimization
    - Create per-request cache opt-out mechanisms
    - Add cache performance tracking with hit/miss ratios
    - Write tests for cache behavior and concurrent access patterns
    - _Requirements: 9.4, 9.5_

- [x] 10. Observability and Metrics
  - [x] 10.1 Implement Prometheus metrics collection
    - Create metrics for requests, errors, latency, tokens, cost, cache hits
    - Add active streams and queue depth gauges for operational monitoring
    - Implement proper metric labeling with provider, model, route, tenant
    - Build /metrics endpoint with Prometheus format export
    - _Requirements: 6.1, 6.2_

  - [x] 10.2 Add OpenTelemetry tracing integration
    - Implement distributed tracing with request_id and route_id on all spans
    - Create spans for route_decision, provider_call, tool_dispatch operations
    - Add trace context propagation through the entire request pipeline
    - Build trace export configuration for various backends
    - _Requirements: 6.3_

  - [x] 10.3 Create structured logging with security controls
    - Implement JSON structured logging with consistent field naming
    - Add automatic PII redaction for Bearer tokens, emails, and sensitive patterns
    - Create capability downgrade logging with clear reasoning
    - Build log level configuration and runtime adjustment
    - _Requirements: 6.5, 6.6, 15.1_

- [x] 11. Security and Privacy Controls
  - [x] 11.1 Implement comprehensive secret management
    - Create secure configuration loading via environment variables
    - Add per-tenant key vault support for provider credentials
    - Implement hot-reload for pricing tables and routing policies
    - Build secret redaction in all logging and error messages
    - _Requirements: 10.1, 10.2, 10.4, 15.1_

  - [x] 11.2 Add privacy protection and data handling
    - Implement automatic PII pattern detection and redaction
    - Create optional encryption-at-rest for cached responses
    - Add prompt body logging controls (hash + metadata by default)
    - Build data retention policies and secure deletion mechanisms
    - _Requirements: 10.5, 10.6, 15.3_

- [ ] 12. Browser Client and CORS Support
  - [ ] 12.1 Create minimal TypeScript SSE client
    - Build tiny TS client for /v1/stream SSE endpoint with onToken/onToolCall/onDone callbacks
    - Add basic connection handling and error recovery
    - Create JWT-based authentication for browser clients (no HMAC secrets in browsers)
    - Write three copy-paste examples: basic chat, tools, structured output
    - _Requirements: 16.1, 16.3_

  - [x] 12.2 Add CORS and compatibility documentation
    - Implement CORS allowlist configuration with default disabled
    - Create compatibility guide mapping Vercel AI SDK features to Go SDK equivalents
    - Add migration examples for common Vercel AI SDK patterns
    - Document what's available now vs v1.1 (dynamic tools, parallel calls, vision)
    - _Requirements: 16.2, 16.4_

- [ ] 13. Testing Framework and Quality Assurance
  - [ ] 13.1 Build comprehensive conformance test suite
    - Create conformance tests covering prompts, tools, errors, streaming stability
    - Implement golden response validation with tolerance handling
    - Add burst testing, cancellation, and backpressure validation
    - Build provider drift detection with nightly regression testing
    - _Requirements: 7.1, 7.2, 17.1, 17.2_

  - [ ] 13.2 Add evaluation harness with performance benchmarks
    - Create table-driven evaluation tests with golden outputs
    - Implement performance benchmarks for latency and throughput targets
    - Add memory usage profiling and leak detection
    - Build CI integration with automated test execution
    - _Requirements: 7.3, 7.4, 17.4_

  - [ ] 13.3 Implement race detection and fuzz testing
    - Add race detector integration in CI for concurrent code paths
    - Create fuzz tests for JSON parser and error mapping functions
    - Implement property-based testing for routing and caching logic
    - Build load testing scenarios with pprof integration
    - _Requirements: 17.1_

- [ ] 14. Deployment and Configuration
  - [ ] 14.1 Create PaaS-friendly deployment configuration
    - Build single binary with embedded default configurations
    - Create environment variable templates and documentation
    - Add Procfile and Dockerfile for various deployment targets
    - Implement configuration validation and startup checks
    - _Requirements: 8.7, 12.4_

  - [ ] 14.2 Add operational tooling and monitoring
    - Create deployment guides for DigitalOcean App Platform and Railway
    - Build example Grafana dashboards for metrics visualization
    - Add operational runbooks for common scenarios and troubleshooting
    - Create configuration examples for different use cases
    - _Requirements: 6.1, 6.2_

- [ ] 15. Documentation and Examples
  - [ ] 15.1 Create focused API documentation and compatibility guide
    - Write Go package documentation with examples for core server-side capabilities
    - Create HTTP API documentation for gateway endpoints matching familiar patterns
    - Build Vercel AI SDK compatibility table showing feature mapping and status
    - Add migration guide for common patterns and use cases
    - _Requirements: 18.3, 18.4_

  - [ ] 15.2 Build essential example applications
    - Create three copy-paste examples: basic chat, tools, structured output
    - Build Next.js integration example using the tiny TS client
    - Add gateway deployment example for DigitalOcean/Railway
    - Create operational monitoring example with Grafana dashboard
    - _Requirements: 16.1, 17.4_