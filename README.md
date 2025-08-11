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

This implements **Task 1: Project Foundation and Core Interfaces** from the specification:

- ✅ Go module structure with proper package organization
- ✅ Core Provider interface with Chat, Stream, Tools, and Cost methods  
- ✅ Base types for Messages, Requests, Responses with proper JSON tags
- ✅ Error model with sentinel errors and Is/As support for classification
- ✅ Build configuration with static binary flags and embedded defaults

## Next Steps

The next tasks in the implementation plan are:

1. **Streaming Architecture Implementation** - Core streaming types and SSE handling
2. **Provider Adapter Framework** - Conformance testing and adapter base types
3. **Type-Safe Tool System** - Tool registration and schema generation

See `.kiro/specs/go-ai-sdk/tasks.md` for the complete implementation plan.

## Requirements Satisfied

This implementation satisfies the following requirements from the specification:

- **1.1, 1.2**: Multi-provider support with unified interface
- **11.1, 11.2**: Error model with proper classification and handling
- **18.1**: Versioning and compatibility with semantic versioning approach