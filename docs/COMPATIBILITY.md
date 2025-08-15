# Vercel AI SDK Compatibility Guide

This document provides a comprehensive mapping between Vercel AI SDK features and their Go AI SDK equivalents, along with migration examples and current implementation status.

## Overview

The Go AI SDK is designed as a **server-first** alternative to the Vercel AI SDK, focusing on production-grade streaming, observability, and multi-provider support. While Vercel AI SDK emphasizes React/frontend integration, Go AI SDK prioritizes backend services with optional browser client support.

## Architecture Comparison

| Aspect | Vercel AI SDK | Go AI SDK |
|--------|---------------|-----------|
| **Primary Use Case** | React/Next.js frontend | Go backend services |
| **Streaming** | React hooks (useChat, useCompletion) | Server-Sent Events (SSE) |
| **Provider Support** | 20+ providers | 5 core providers (OpenAI, Anthropic, Cohere, Bedrock, Ollama) |
| **Tool Calling** | JavaScript functions | Go structs with JSON Schema |
| **Caching** | Client-side React state | Server-side deterministic caching |
| **Authentication** | API keys in frontend | HMAC (server) + JWT (browser) |
| **Observability** | Basic logging | Prometheus + OpenTelemetry |

## Comprehensive Feature Mapping

### Core Chat Functionality

#### Vercel AI SDK (JavaScript/TypeScript)
```typescript
import { openai } from '@ai-sdk/openai';
import { generateText, streamText } from 'ai';

// Non-streaming
const { text } = await generateText({
  model: openai('gpt-4'),
  prompt: 'Hello, world!',
});

// Streaming
const { textStream } = await streamText({
  model: openai('gpt-4'),
  prompt: 'Hello, world!',
});
```

#### Go AI SDK Equivalent
```go
import (
    "github.com/example/go-ai-sdk/internal/provider/openai"
    "github.com/example/go-ai-sdk/internal/types"
)

// Non-streaming
provider := openai.NewProvider(apiKey)
response, err := provider.Chat(ctx, types.ChatRequest{
    Messages: []types.Message{{
        Role: types.RoleUser,
        Content: []types.Content{{Type: "text", Data: "Hello, world!"}},
    }},
    Model: "gpt-4",
})

// Streaming
stream, err := provider.Stream(ctx, types.ChatRequest{
    Messages: []types.Message{{
        Role: types.RoleUser,
        Content: []types.Content{{Type: "text", Data: "Hello, world!"}},
    }},
    Model: "gpt-4",
    Stream: true,
})
```

### React Hooks → SSE Client

#### Vercel AI SDK (React)
```typescript
import { useChat } from 'ai/react';

function ChatComponent() {
  const { messages, input, handleInputChange, handleSubmit } = useChat();
  
  return (
    <div>
      {messages.map(m => (
        <div key={m.id}>{m.content}</div>
      ))}
      <form onSubmit={handleSubmit}>
        <input value={input} onChange={handleInputChange} />
      </form>
    </div>
  );
}
```

#### Go AI SDK Equivalent (Browser Client)
```typescript
// Minimal TypeScript SSE client (to be implemented in task 12.1)
import { GoAIClient } from '@go-ai-sdk/client';

const client = new GoAIClient({
  baseURL: 'https://your-gateway.com',
  apiKey: 'your-jwt-token'
});

const stream = client.stream({
  messages: [{ role: 'user', content: 'Hello!' }],
  model: 'gpt-4'
});

stream.onToken((token) => {
  // Update UI with new token
});

stream.onDone((usage) => {
  // Handle completion
});
```

### Tool Calling

#### Vercel AI SDK (JavaScript)
```typescript
import { tool } from 'ai';

const weatherTool = tool({
  description: 'Get weather for a location',
  parameters: z.object({
    location: z.string(),
  }),
  execute: async ({ location }) => {
    return { temperature: '72°F', condition: 'sunny' };
  },
});

const { text } = await generateText({
  model: openai('gpt-4'),
  tools: { weather: weatherTool },
  prompt: 'What is the weather in San Francisco?',
});
```

#### Go AI SDK Equivalent
```go
type WeatherArgs struct {
    Location string `json:"location" jsonschema:"description=Location to get weather for"`
}

type WeatherTool struct{}

func (w *WeatherTool) Name() string { return "weather" }
func (w *WeatherTool) Description() string { return "Get weather for a location" }
func (w *WeatherTool) Schema() *jsonschema.Schema {
    return tools.GenerateSchema[WeatherArgs]()
}
func (w *WeatherTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
    var weatherArgs WeatherArgs
    if err := json.Unmarshal(args, &weatherArgs); err != nil {
        return nil, err
    }
    return map[string]string{
        "temperature": "72°F",
        "condition": "sunny",
    }, nil
}

// Register and use
registry := tools.NewRegistry()
registry.Register(&WeatherTool{})

response, err := provider.Chat(ctx, types.ChatRequest{
    Messages: []types.Message{{
        Role: types.RoleUser,
        Content: []types.Content{{Type: "text", Data: "What is the weather in San Francisco?"}},
    }},
    Tools: registry.GetToolDefinitions(),
})
```

### Structured Outputs

#### Vercel AI SDK
```typescript
import { z } from 'zod';

const schema = z.object({
  name: z.string(),
  age: z.number(),
});

const { object } = await generateObject({
  model: openai('gpt-4'),
  schema,
  prompt: 'Generate a person',
});
```

#### Go AI SDK Equivalent
```go
type Person struct {
    Name string `json:"name" jsonschema:"description=Person's name"`
    Age  int    `json:"age" jsonschema:"description=Person's age"`
}

structured := structured.New[Person](structured.Config{
    Strict: true, // Enforce strict JSON mode
})

response, err := provider.Chat(ctx, types.ChatRequest{
    Messages: []types.Message{{
        Role: types.RoleUser,
        Content: []types.Content{{Type: "text", Data: "Generate a person"}},
    }},
    ResponseFormat: &types.ResponseFormat{
        Type: "json_object",
        Schema: structured.Schema(),
    },
})

person, err := structured.Validate(response.Messages[0].Content[0].Data.(string))
```

## Migration Examples

### 1. Simple Chat Application

#### Before (Vercel AI SDK + Next.js)
```typescript
// pages/api/chat.ts
import { openai } from '@ai-sdk/openai';
import { streamText } from 'ai';

export default async function handler(req: Request) {
  const { messages } = await req.json();
  
  const result = await streamText({
    model: openai('gpt-4'),
    messages,
  });
  
  return result.toAIStreamResponse();
}

// components/Chat.tsx
import { useChat } from 'ai/react';

export default function Chat() {
  const { messages, input, handleInputChange, handleSubmit } = useChat();
  // ... render logic
}
```

#### After (Go AI SDK + Gateway)
```go
// Gateway deployment (single binary)
func main() {
    config := gateway.DefaultConfig()
    config.CORS.Enabled = true
    config.CORS.AllowOrigins = []string{"https://your-frontend.com"}
    
    server := gateway.NewServer(config, slog.Default())
    server.Start(context.Background())
}
```

```typescript
// Frontend (minimal client)
const client = new GoAIClient({
  baseURL: 'https://your-gateway.com',
  apiKey: await getJWTToken()
});

const stream = client.stream({ messages, model: 'gpt-4' });
// Handle stream events...
```

### 2. Tool-Enabled Assistant

#### Before (Vercel AI SDK)
```typescript
const tools = {
  weather: tool({
    description: 'Get weather',
    parameters: z.object({ location: z.string() }),
    execute: async ({ location }) => getWeather(location),
  }),
  search: tool({
    description: 'Search web',
    parameters: z.object({ query: z.string() }),
    execute: async ({ query }) => searchWeb(query),
  }),
};

const { text } = await generateText({
  model: openai('gpt-4'),
  tools,
  prompt: userMessage,
});
```

#### After (Go AI SDK)
```go
// Define tools as Go structs
type WeatherTool struct{}
type SearchTool struct{}

// Implement Tool interface for each...

// Register tools
registry := tools.NewRegistry()
registry.Register(&WeatherTool{})
registry.Register(&SearchTool{})

// Use with provider
response, err := provider.Chat(ctx, types.ChatRequest{
    Messages: messages,
    Tools: registry.GetToolDefinitions(),
})

// Handle tool calls in stream
for event := range stream.Events() {
    switch event.Type {
    case types.EventTypeToolCall:
        result := registry.Execute(ctx, event.Data.(types.ToolCallEvent))
        // Send tool result back...
    }
}
```

## Detailed Feature Compatibility Matrix

### ✅ Available Now (MVP)

| Vercel AI SDK Feature | Go AI SDK Equivalent | Status | Implementation Notes |
|----------------------|---------------------|--------|---------------------|
| **Core Functions** | | | |
| `generateText()` | `provider.Chat()` | ✅ Complete | Non-streaming chat completion |
| `streamText()` | `provider.Stream()` | ✅ Complete | Token-level streaming with SSE |
| `generateObject()` | `structured.Validate[T]()` | ✅ Complete | Type-safe JSON with Go generics |
| `streamObject()` | `structured.ValidateStream[T]()` | ✅ Complete | Streaming structured output |
| **React Hooks** | | | |
| `useChat()` | SSE Client + React state | ✅ Basic | Minimal TypeScript client |
| `useCompletion()` | SSE Client + React state | ✅ Basic | Single completion pattern |
| `useAssistant()` | Custom implementation | ❌ Not planned | Use custom React patterns |
| **Tool System** | | | |
| `tool()` function | `Tool` interface | ✅ Complete | Go struct-based with JSON Schema |
| JavaScript tool execution | Go method execution | ✅ Complete | Type-safe with validation |
| Parallel tool calls | Sequential execution | 🔄 v1.1 | Parallel execution planned |
| Dynamic tool discovery | Static registration | 🔄 v1.1 | Runtime discovery planned |
| **Streaming** | | | |
| `createStreamableValue()` | `StreamEvent` types | ✅ Complete | Standardized SSE events |
| `readStreamableValue()` | SSE client parsing | ✅ Complete | Event-driven parsing |
| Stream cancellation | Context cancellation | ✅ Complete | Go context-based |
| **Provider Support** | | | |
| OpenAI | `openai.Provider` | ✅ Complete | Full API compatibility |
| Anthropic | `anthropic.Provider` | ✅ Complete | Claude API support |
| Google | `google.Provider` | 🔄 v1.1 | Gemini support planned |
| Cohere | `cohere.Provider` | ✅ Complete | Command models |
| Mistral | `mistral.Provider` | 🔄 v1.1 | Planned for v1.1 |
| AWS Bedrock | `bedrock.Provider` | ✅ Complete | Multi-model support |
| Ollama | `ollama.Provider` | ✅ Complete | Local model support |
| **Authentication** | | | |
| API keys in frontend | JWT tokens | ✅ Complete | Secure browser authentication |
| Server-side API keys | HMAC authentication | ✅ Complete | Server-to-server security |
| **Error Handling** | | | |
| Generic errors | Structured `APIError` | ✅ Complete | Typed error codes |
| Retry logic | Automatic retries | ✅ Complete | Exponential backoff |
| **Caching** | | | |
| Client-side caching | Server-side caching | ✅ Complete | Deterministic request hashing |
| No built-in caching | Redis/Memory backends | ✅ Complete | Pluggable storage |
| **Observability** | | | |
| Basic logging | Prometheus metrics | ✅ Complete | Production observability |
| No tracing | OpenTelemetry tracing | ✅ Complete | Distributed tracing |
| **Configuration** | | | |
| Per-request config | Policy-driven routing | ✅ Complete | YAML-based policies |
| Manual provider selection | Automatic fallbacks | ✅ Complete | Health-based routing |

## Current Implementation Status

### ✅ Available Now (MVP)

| Feature | Status | Go AI SDK Implementation |
|---------|--------|-------------------------|
| **Multi-provider support** | ✅ Complete | OpenAI, Anthropic, Cohere, Bedrock, Ollama |
| **Streaming responses** | ✅ Complete | Server-Sent Events with backpressure |
| **Tool calling** | ✅ Complete | Type-safe Go structs → JSON Schema |
| **Structured outputs** | ✅ Complete | Generic validation with fallbacks |
| **Routing & fallbacks** | ✅ Complete | Policy-driven with retry budgets |
| **Caching** | ✅ Complete | Deterministic with in-flight deduplication |
| **Authentication** | ✅ Complete | HMAC (server) + JWT (browser) |
| **Observability** | ✅ Complete | Prometheus + OpenTelemetry |
| **Error handling** | ✅ Complete | Standardized error codes |
| **CORS support** | ✅ Complete | Allowlist-based configuration |

### ⚠️ Planned for v1.1

| Feature | Status | Notes |
|---------|--------|-------|
| **Dynamic tool discovery** | 🔄 Planned | Runtime tool registration |
| **Parallel tool calls** | 🔄 Planned | Concurrent tool execution |
| **Vision/multimodal** | 🔄 Planned | Image and document processing |
| **Batch processing** | 🔄 Planned | Bulk request handling |
| **Fine-tuned models** | 🔄 Planned | Custom model support |
| **Embeddings** | 🔄 Planned | Vector generation |

### ❌ Explicitly Not Included

| Vercel AI SDK Feature | Reason | Alternative |
|----------------------|--------|-------------|
| **React hooks** | Server-first architecture | Minimal TypeScript SSE client |
| **RSC streaming** | Not applicable to Go | Standard HTTP streaming |
| **UI components** | Backend focus | Frontend integration examples |
| **Client-side state** | Server-side caching | Deterministic response caching |

## Browser Integration

### CORS Configuration

The Go AI SDK gateway supports CORS for browser clients but requires explicit configuration:

```yaml
# gateway-config.yaml
cors:
  enabled: true
  allow_origins:
    - "https://your-frontend.com"
    - "http://localhost:3000"  # Development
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

### Authentication for Browsers

Unlike Vercel AI SDK which often uses API keys directly in frontend code, Go AI SDK uses secure JWT tokens:

```typescript
// Get short-lived JWT token (≤10 minutes)
const jwtToken = await fetch('/auth/token', {
  method: 'POST',
  headers: { 'Authorization': `Bearer ${serverApiKey}` }
}).then(r => r.json());

// Use JWT for browser requests
const client = new GoAIClient({
  baseURL: 'https://gateway.com',
  apiKey: jwtToken.token
});
```

## Performance Characteristics

| Metric | Vercel AI SDK | Go AI SDK |
|--------|---------------|-----------|
| **First token latency** | ~200-500ms | Target ≤300ms |
| **Memory usage** | Varies by runtime | Bounded channels + pools |
| **Concurrent streams** | Limited by runtime | Configurable (default 200/tenant) |
| **Request size limit** | Provider dependent | 256KB (configurable) |
| **Response caching** | Client-side only | Server-side deterministic |

## Migration Checklist

### From Vercel AI SDK to Go AI SDK

- [ ] **Replace React hooks** with SSE client integration
- [ ] **Convert JavaScript tools** to Go struct implementations  
- [ ] **Move API keys** from frontend to secure gateway configuration
- [ ] **Update authentication** from API keys to JWT tokens for browsers
- [ ] **Configure CORS** allowlist for your frontend domains
- [ ] **Set up observability** with Prometheus metrics and tracing
- [ ] **Implement error handling** using standardized error codes
- [ ] **Test streaming** with proper backpressure and cancellation
- [ ] **Validate tool schemas** using Go struct tags and JSON Schema
- [ ] **Configure routing policies** for multi-provider fallbacks

### Deployment Considerations

1. **Single Binary**: Go AI SDK gateway deploys as one static binary
2. **Environment Variables**: Configure via env vars (PaaS-friendly)
3. **Health Checks**: Use `/live` and `/ready` endpoints
4. **Scaling**: Horizontal scaling with shared Redis cache
5. **Monitoring**: Built-in Prometheus metrics at `/metrics`

## Getting Help

- **Documentation**: See `docs/` directory for detailed guides
- **Examples**: Check `examples/` for integration patterns
- **Issues**: Report compatibility issues on GitHub
- **Migration Support**: See migration examples in `examples/migration/`

This compatibility guide will be updated as new features are implemented and community feedback is received.