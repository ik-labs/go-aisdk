# Anthropic Claude Adapter

This package implements the Provider interface for Anthropic's Claude models, enabling seamless integration with the Go AI SDK.

## Features

- **Full Claude API Support**: Compatible with Claude 3.5 Sonnet, Claude 3.5 Haiku, Claude 3 Opus, and other Claude models
- **Streaming Responses**: Real-time token streaming with proper event handling
- **Tool Calling**: Type-safe tool calling with automatic JSON schema generation
- **Vision Capabilities**: Support for image analysis (requires base64 encoded images)
- **Error Mapping**: Comprehensive error handling with proper retry logic
- **Cost Tracking**: Accurate cost calculation based on actual token usage

## Supported Models

- `claude-3-5-sonnet-20241022` (default)
- `claude-3-5-haiku-20241022`
- `claude-3-opus-20240229`
- `claude-3-sonnet-20240229`
- `claude-3-haiku-20240307`

## Configuration

```go
import "github.com/example/go-ai-sdk/internal/provider/anthropic"

config := anthropic.Config{
    APIKey:  "your-anthropic-api-key",
    BaseURL: "https://api.anthropic.com", // optional, uses default
    Models:  []string{"claude-3-5-sonnet-20241022"}, // optional, uses defaults
}

adapter := anthropic.NewAdapter(config)
```

## Usage Examples

### Basic Chat

```go
req := types.ChatRequest{
    Model: "claude-3-5-sonnet-20241022",
    Messages: []types.Message{
        {
            Role: types.RoleSystem,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "You are a helpful assistant."},
            },
        },
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "Hello, how are you?"},
            },
        },
    },
    MaxTokens: 1000,
}

response, err := adapter.Chat(ctx, req)
if err != nil {
    log.Fatal(err)
}

fmt.Println(response.Messages[0].Content[0].Data)
```

### Streaming Chat

```go
stream, err := adapter.Stream(ctx, req)
if err != nil {
    log.Fatal(err)
}
defer stream.Close()

for event := range stream.Events() {
    switch event.Type {
    case types.EventTypeToken:
        if tokenEvent, ok := event.Data.(types.TokenEvent); ok {
            fmt.Print(tokenEvent.Delta)
        }
    case types.EventTypeDone:
        fmt.Println("\nStream completed")
    case types.EventTypeError:
        fmt.Printf("Error: %v\n", event.Data)
    }
}
```

### Tool Calling

```go
req := types.ChatRequest{
    Model: "claude-3-5-sonnet-20241022",
    Messages: []types.Message{
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "What's the weather in San Francisco?"},
            },
        },
    },
    Tools: []types.ToolDefinition{
        {
            Name:        "get_weather",
            Description: "Get current weather for a location",
            Schema: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "location": map[string]interface{}{
                        "type": "string",
                        "description": "City and state/country",
                    },
                },
                "required": []string{"location"},
            },
        },
    },
    MaxTokens: 1000,
}

response, err := adapter.Chat(ctx, req)
if err != nil {
    log.Fatal(err)
}

// Handle tool calls
for _, toolCall := range response.Messages[0].ToolCalls {
    fmt.Printf("Tool: %s, Args: %s\n", toolCall.Name, string(toolCall.Arguments))
}
```

## Anthropic-Specific Features

### System Messages

Anthropic handles system messages differently from other providers. The adapter automatically:

1. Extracts system messages from the message list
2. Combines multiple system messages into a single system parameter
3. Sends only user/assistant messages in the messages array

### Sequential Tool Processing

Unlike OpenAI, Anthropic processes tools sequentially rather than in parallel. The adapter handles this by:

1. Processing tool calls one at a time
2. Maintaining proper tool call/result ordering
3. Setting `ParallelToolCalls: false` in capabilities

### Content Blocks

Anthropic uses content blocks for different types of content. The adapter handles:

- Text content blocks
- Tool use content blocks  
- Tool result content blocks
- Image content blocks (for vision)

## Error Handling

The adapter maps Anthropic API errors to standard error codes:

| Anthropic Error | Standard Code | Retryable |
|----------------|---------------|-----------|
| `invalid_request_error` | `invalid_params` | No |
| `authentication_error` | `auth_failed` | No |
| `permission_error` | `auth_failed` | No |
| `rate_limit_error` | `rate_limited` | Yes |
| `api_error` | `provider_unavailable` | Yes |
| `overloaded_error` | `provider_unavailable` | Yes |

## Streaming Events

The adapter emits the following streaming events:

- `token`: Text deltas from Claude
- `tool_call`: When Claude wants to use a tool
- `done`: Stream completion with usage and cost
- `error`: Any errors during streaming
- `heartbeat`: Keep-alive events

## Cost Calculation

Costs are calculated using current Anthropic pricing:

| Model | Input (per 1K tokens) | Output (per 1K tokens) |
|-------|----------------------|------------------------|
| Claude 3.5 Sonnet | $0.003 | $0.015 |
| Claude 3.5 Haiku | $0.00025 | $0.00125 |
| Claude 3 Opus | $0.015 | $0.075 |
| Claude 3 Sonnet | $0.003 | $0.015 |
| Claude 3 Haiku | $0.00025 | $0.00125 |

## Testing

Run the test suite:

```bash
# Unit tests
go test ./internal/provider/anthropic

# Integration tests (requires API key)
ANTHROPIC_API_KEY=your-key go test ./internal/provider/anthropic -v

# Conformance tests
ANTHROPIC_API_KEY=your-key go test ./internal/provider/anthropic -run TestConformance

# Benchmarks
ANTHROPIC_API_KEY=your-key go test ./internal/provider/anthropic -bench=.
```

## Limitations

1. **JSON Mode**: Anthropic doesn't have explicit JSON mode like OpenAI. Use structured prompts instead.
2. **Parallel Tools**: Claude processes tools sequentially, not in parallel.
3. **Vision**: Requires base64-encoded images, not URLs.
4. **Context Length**: Varies by model (up to 200K tokens for Claude 3.5 Sonnet).

## Registry Integration

Register the adapter with the provider registry:

```go
import (
    "github.com/example/go-ai-sdk/internal/provider"
    "github.com/example/go-ai-sdk/internal/provider/anthropic"
)

registry := provider.NewRegistry()

err := anthropic.RegisterWithRegistry(registry, anthropic.Config{
    APIKey: "your-anthropic-api-key",
})
if err != nil {
    log.Fatal(err)
}

// Use through registry
provider, err := registry.Get("anthropic")
if err != nil {
    log.Fatal(err)
}
```

## Environment Variables

The adapter respects these environment variables:

- `ANTHROPIC_API_KEY`: API key for authentication
- `ANTHROPIC_BASE_URL`: Custom base URL (defaults to https://api.anthropic.com)

## Contributing

When contributing to the Anthropic adapter:

1. Follow the Provider interface exactly
2. Add tests for new features
3. Update cost calculations when pricing changes
4. Maintain compatibility with the conformance test suite
5. Document any Anthropic-specific behavior

## References

- [Anthropic API Documentation](https://docs.anthropic.com/claude/reference/)
- [Claude Model Specifications](https://docs.anthropic.com/claude/docs/models-overview)
- [Anthropic Pricing](https://www.anthropic.com/pricing)