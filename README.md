# Go AI SDK

A Go-first alternative to the Vercel AI SDK, providing a unified, streaming-first, multi-provider LLM API with typed tool-calling, routing/fallbacks, retries, and observability.

## Project Structure

```
.
├── cmd/
│   └── gateway/           # Gateway service entry point
├── internal/
│   ├── types/            # Core data types and error model
│   └── provider/         # Provider interface and registry
├── configs/              # Default configuration files
├── bin/                  # Built binaries (created by make)
├── Makefile             # Build automation
├── Dockerfile           # Container build
├── Procfile             # PaaS deployment
└── .env.example         # Environment variable template
```

## Core Components

### Types Package (`internal/types/`)

- **Message Types**: Core message structures with proper JSON serialization
- **Request/Response Types**: Chat requests, streaming events, and responses
- **Error Model**: Standardized error handling with sentinel errors and Is/As support

### Provider Package (`internal/provider/`)

- **Provider Interface**: Common interface for all AI providers
- **Registry**: Thread-safe provider registration and lookup
- **Stream Interface**: Streaming response handling

## Building

```bash
# Build for current platform
make gateway-local

# Build for Linux (production)
make gateway

# Run tests
make test

# Format and lint
make fmt
make vet
```

## Configuration

Copy `.env.example` to `.env` and configure your provider API keys:

```bash
cp .env.example .env
# Edit .env with your API keys
```

## Development Status

This project is actively under development with most core features complete:

- ✅ **Multi-provider support** - OpenAI, Anthropic, Cohere, AWS Bedrock, Ollama
- ✅ **Streaming architecture** - Token-level streaming with Server-Sent Events
- ✅ **Type-safe tools** - Go structs with automatic JSON Schema generation
- ✅ **Structured outputs** - Schema validation with retry and fallback logic
- ✅ **Intelligent routing** - Policy-driven provider selection with fallbacks
- ✅ **Comprehensive observability** - Prometheus metrics and OpenTelemetry tracing
- ✅ **Gateway service** - HTTP/SSE endpoints with authentication and CORS
- ✅ **Caching layer** - Deterministic caching with in-flight deduplication
- ✅ **Security controls** - HMAC + JWT authentication, PII redaction

See [Feature Status](docs/FEATURE_STATUS.md) for detailed implementation status and roadmap.

## Documentation

- **[Compatibility Guide](docs/COMPATIBILITY.md)** - Mapping from Vercel AI SDK to Go AI SDK
- **[Migration Examples](docs/MIGRATION_EXAMPLES.md)** - Practical migration patterns
- **[Feature Status](docs/FEATURE_STATUS.md)** - Current features and roadmap
- **[CORS Configuration](configs/cors-examples.yaml)** - Browser integration examples

## Browser Integration

The Go AI SDK supports browser clients through CORS-enabled endpoints and JWT authentication:

```yaml
# Enable CORS for browser clients
cors:
  enabled: true
  allow_origins:
    - "https://your-app.com"
  allow_credentials: true
```

See the [Migration Examples](docs/MIGRATION_EXAMPLES.md) for complete browser integration patterns.

## Requirements Satisfied

This implementation satisfies the following requirements from the specification:

- **1.1, 1.2**: Multi-provider support with unified interface
- **11.1, 11.2**: Error model with proper classification and handling
- **18.1**: Versioning and compatibility with semantic versioning approach