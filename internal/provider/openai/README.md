# OpenAI Provider Adapter

This package implements the OpenAI provider adapter for the Go AI SDK, providing access to OpenAI's GPT models through a unified interface.

## Features

- ✅ **Chat Completions**: Both streaming and non-streaming
- ✅ **Tool Calling**: Function calling with JSON schema validation
- ✅ **JSON Mode**: Structured output with JSON response format
- ✅ **Vision Support**: Multi-modal inputs (images + text)
- ✅ **Parallel Tool Calls**: Multiple tool calls in a single response
- ✅ **Cost Calculation**: Accurate token-based pricing
- ✅ **Error Handling**: Comprehensive error mapping and retry logic
- ✅ **Rate Limiting**: Proper handling of 429 responses with retry-after
- ✅ **Streaming Safety**: Backpressure handling and resource management

## Supported Models

- `gpt-4o` - Latest GPT-4 Omni model
- `gpt-4o-mini` - Faster, cost-effective GPT-4 Omni
- `gpt-4-turbo` - GPT-4 Turbo with 128K context
- `gpt-4` - Original GPT-4 model
- `gpt-3.5-turbo` - Fast and efficient model

## Configuration

```go
import "github.com/example/go-ai-sdk/internal/provider/openai"

config := openai.Config{
    APIKey:     "your-openai-api-key",
    BaseURL:    "https://api.openai.com/v1", // Optional, uses default
    HTTPClient: &http.Client{Timeout: 30 * time.Second}, // Optional
    Models:     []string{"gpt-4o", "gpt-4o-mini"}, // Optional, uses defaults
}

adapter := openai.NewAdapter(config)
```

## Usage Examples

### Basic Chat Completion

```go
req := types.ChatRequest{
    Messages: []types.Message{
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "What is the capital of France?"},
            },
        },
    },
    Model:     "gpt-4o-mini",
    MaxTokens: 50,
}

resp, err := adapter.Chat(context.Background(), req)
if err != nil {
    log.Fatal(err)
}

fmt.Println(resp.Messages[0].Content[0].Data)
```

### Streaming Chat

```go
req := types.ChatRequest{
    Messages: []types.Message{
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "Tell me a story"},
            },
        },
    },
    Model: "gpt-4o-mini",
}

stream, err := adapter.Stream(context.Background(), req)
if err != nil {
    log.Fatal(err)
}
defer stream.Close()

for event := range stream.Events() {
    switch event.Type {
    case types.EventTypeToken:
        if tokenData, ok := event.Data.(types.TokenEvent); ok {
            fmt.Print(tokenData.Delta)
        }
    case types.EventTypeDone:
        fmt.Println("\nStream complete")
        return
    case types.EventTypeError:
        if errorData, ok := event.Data.(types.ErrorEvent); ok {
            fmt.Printf("Error: %s\n", errorData.Message)
        }
        return
    }
}
```

### Tool Calling

```go
req := types.ChatRequest{
    Messages: []types.Message{
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "What's the weather in NYC?"},
            },
        },
    },
    Model: "gpt-4o-mini",
    Tools: []types.ToolDefinition{
        {
            Name:        "get_weather",
            Description: "Get current weather for a location",
            Schema: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "location": map[string]interface{}{
                        "type": "string",
                        "description": "City and state",
                    },
                },
                "required": []string{"location"},
            },
        },
    },
}

resp, err := adapter.Chat(context.Background(), req)
if err != nil {
    log.Fatal(err)
}

// Check for tool calls
for _, toolCall := range resp.Messages[0].ToolCalls {
    fmt.Printf("Tool: %s, Args: %s\n", toolCall.Name, string(toolCall.Arguments))
}
```

### JSON Mode

```go
req := types.ChatRequest{
    Messages: []types.Message{
        {
            Role: types.RoleUser,
            Content: []types.Content{
                {Type: types.ContentTypeText, Data: "Return user info as JSON with name and age fields"},
            },
        },
    },
    Model:    "gpt-4o-mini",
    JSONMode: true,
}

resp, err := adapter.Chat(context.Background(), req)
if err != nil {
    log.Fatal(err)
}

// Response will be valid JSON
var result map[string]interface{}
json.Unmarshal([]byte(resp.Messages[0].Content[0].Data.(string)), &result)
```

## Capabilities

The OpenAI adapter supports the following capabilities:

```go
caps := adapter.Capabilities()
// caps.Tools = true              // Function calling
// caps.JSONMode = true           // JSON response format
// caps.Vision = true             // Image inputs
// caps.ParallelToolCalls = true  // Multiple tool calls
// caps.MaxTokens = 128000        // Context window
// caps.StreamGranularity = "token" // Token-level streaming
```

## Error Handling

The adapter maps OpenAI API errors to standard error codes:

- `invalid_request_error` → `types.ErrInvalidParams`
- `authentication_error` → `types.ErrAuthFailed`
- `rate_limit_error` → `types.ErrRateLimited` (with retry-after)
- `server_error` → `types.ErrProviderUnavailable`

Rate limited requests include retry timing information:

```go
if apiErr, ok := err.(*types.APIError); ok {
    if apiErr.Code == types.ErrRateLimited {
        retryAfter := apiErr.Data.RetryAfterMS
        fmt.Printf("Rate limited, retry after %d ms\n", retryAfter)
    }
}
```

## Cost Calculation

The adapter provides accurate cost calculations based on OpenAI's pricing:

```go
usage := types.TokenUsage{
    PromptTokens:     100,
    CompletionTokens: 50,
    Model:           "gpt-4o-mini",
    Provider:        "openai",
}

cost := adapter.Cost(usage)
fmt.Printf("Total cost: $%.6f\n", cost.TotalCost)
```

## Testing

Run unit tests:
```bash
go test ./internal/provider/openai/...
```

Run integration tests (requires `OPENAI_API_KEY`):
```bash
OPENAI_API_KEY=your-key go test ./internal/provider/openai/... -v
```

Run conformance tests:
```bash
OPENAI_API_KEY=your-key go test ./internal/provider/openai/... -run TestOpenAIConformance -v
```

## Rate Limiting

The adapter handles OpenAI's rate limits gracefully:

- Parses `Retry-After` headers
- Returns `types.ErrRateLimited` with retry timing
- Marks rate limit errors as temporary for retry logic
- Supports exponential backoff in higher-level retry mechanisms

## Security

- API keys are never logged or exposed in error messages
- Request/response bodies can be optionally logged (disabled by default)
- Supports custom HTTP clients for proxy/TLS configuration
- Validates input sizes to prevent abuse

## Performance

- Zero-copy streaming where possible
- Efficient JSON parsing with safety limits
- Connection pooling via HTTP client
- Bounded memory usage with backpressure handling
- Token-level streaming for real-time applications

## Limitations

- Vision capabilities require GPT-4 models
- JSON mode requires explicit instruction in the prompt
- Tool calling has a limit of ~8 tools per request
- Maximum context window varies by model (4K-128K tokens)