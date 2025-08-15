# Migration Examples: Vercel AI SDK → Go AI SDK

This document provides practical, copy-paste examples for migrating common Vercel AI SDK patterns to the Go AI SDK.

## Table of Contents

1. [Basic Chat Application](#basic-chat-application)
2. [Streaming Chat with Tools](#streaming-chat-with-tools)
3. [Structured Output Generation](#structured-output-generation)
4. [Multi-Provider Routing](#multi-provider-routing)
5. [Authentication & Security](#authentication--security)
6. [Error Handling](#error-handling)
7. [Browser Integration](#browser-integration)

## Basic Chat Application

### Before: Vercel AI SDK + Next.js

```typescript
// pages/api/chat.ts
import { openai } from '@ai-sdk/openai';
import { streamText } from 'ai';

export default async function handler(req: Request) {
  const { messages } = await req.json();
  
  const result = await streamText({
    model: openai('gpt-4'),
    messages,
    temperature: 0.7,
    maxTokens: 1000,
  });
  
  return result.toAIStreamResponse();
}

// components/Chat.tsx
import { useChat } from 'ai/react';

export default function Chat() {
  const { messages, input, handleInputChange, handleSubmit, isLoading } = useChat({
    api: '/api/chat',
  });

  return (
    <div>
      <div>
        {messages.map(message => (
          <div key={message.id}>
            <strong>{message.role}:</strong> {message.content}
          </div>
        ))}
      </div>
      
      <form onSubmit={handleSubmit}>
        <input
          value={input}
          onChange={handleInputChange}
          disabled={isLoading}
          placeholder="Type your message..."
        />
        <button type="submit" disabled={isLoading}>
          Send
        </button>
      </form>
    </div>
  );
}
```

### After: Go AI SDK Gateway + Minimal Client

```go
// cmd/gateway/main.go
package main

import (
    "context"
    "log/slog"
    "os"
    
    "github.com/example/go-ai-sdk/internal/gateway"
)

func main() {
    // Configure gateway
    config := gateway.DefaultConfig()
    
    // Enable CORS for frontend
    config.CORS.Enabled = true
    config.CORS.AllowOrigins = []string{
        "http://localhost:3000",  // Development
        "https://your-app.com",   // Production
    }
    
    // Configure authentication
    config.Auth.HMACSecretKey = os.Getenv("HMAC_SECRET_KEY")
    config.Auth.JWTSecretKey = os.Getenv("JWT_SECRET_KEY")
    
    // Create and start server
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
    server := gateway.NewServer(config, logger)
    
    if err := gateway.RunWithGracefulShutdown(server, logger); err != nil {
        logger.Error("Server failed", "error", err)
        os.Exit(1)
    }
}
```

```typescript
// frontend/lib/ai-client.ts (Minimal TypeScript client - to be implemented in task 12.1)
export class GoAIClient {
  constructor(private config: { baseURL: string; apiKey: string }) {}
  
  async stream(request: ChatRequest): Promise<ChatStream> {
    const response = await fetch(`${this.config.baseURL}/v1/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${this.config.apiKey}`,
        'X-Event-Stream-Version': '1',
      },
      body: JSON.stringify(request),
    });
    
    return new ChatStream(response);
  }
}

class ChatStream {
  private eventSource: EventSource;
  
  constructor(private response: Response) {
    // Implementation details in task 12.1
  }
  
  onToken(callback: (token: string) => void) { /* ... */ }
  onDone(callback: (usage: Usage) => void) { /* ... */ }
  onError(callback: (error: Error) => void) { /* ... */ }
}

// components/Chat.tsx (React component using Go AI SDK)
import { useState } from 'react';
import { GoAIClient } from '../lib/ai-client';

export default function Chat() {
  const [messages, setMessages] = useState([]);
  const [input, setInput] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  
  const client = new GoAIClient({
    baseURL: process.env.NEXT_PUBLIC_GATEWAY_URL,
    apiKey: await getJWTToken(), // Get from your auth system
  });
  
  const handleSubmit = async (e) => {
    e.preventDefault();
    if (!input.trim()) return;
    
    const newMessages = [...messages, { role: 'user', content: input }];
    setMessages(newMessages);
    setInput('');
    setIsLoading(true);
    
    try {
      const stream = await client.stream({
        messages: newMessages,
        model: 'gpt-4',
        temperature: 0.7,
        max_tokens: 1000,
      });
      
      let assistantMessage = '';
      
      stream.onToken((token) => {
        assistantMessage += token;
        setMessages([...newMessages, { role: 'assistant', content: assistantMessage }]);
      });
      
      stream.onDone((usage) => {
        setIsLoading(false);
        console.log('Usage:', usage);
      });
      
      stream.onError((error) => {
        setIsLoading(false);
        console.error('Stream error:', error);
      });
      
    } catch (error) {
      setIsLoading(false);
      console.error('Request failed:', error);
    }
  };
  
  return (
    <div>
      <div>
        {messages.map((message, index) => (
          <div key={index}>
            <strong>{message.role}:</strong> {message.content}
          </div>
        ))}
      </div>
      
      <form onSubmit={handleSubmit}>
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          disabled={isLoading}
          placeholder="Type your message..."
        />
        <button type="submit" disabled={isLoading}>
          Send
        </button>
      </form>
    </div>
  );
}
```

## Streaming Chat with Tools

### Before: Vercel AI SDK

```typescript
import { openai } from '@ai-sdk/openai';
import { streamText, tool } from 'ai';
import { z } from 'zod';

const weatherTool = tool({
  description: 'Get current weather for a location',
  parameters: z.object({
    location: z.string().describe('The city and state, e.g. San Francisco, CA'),
  }),
  execute: async ({ location }) => {
    // Call weather API
    const weather = await getWeatherData(location);
    return { temperature: weather.temp, condition: weather.condition };
  },
});

export default async function handler(req: Request) {
  const { messages } = await req.json();
  
  const result = await streamText({
    model: openai('gpt-4'),
    messages,
    tools: { weather: weatherTool },
  });
  
  return result.toAIStreamResponse();
}
```

### After: Go AI SDK

```go
// internal/tools/weather.go
package tools

import (
    "context"
    "encoding/json"
    "fmt"
    
    "github.com/example/go-ai-sdk/internal/tools"
)

type WeatherArgs struct {
    Location string `json:"location" jsonschema:"description=The city and state, e.g. San Francisco, CA"`
}

type WeatherResult struct {
    Temperature string `json:"temperature"`
    Condition   string `json:"condition"`
}

type WeatherTool struct {
    apiKey string
}

func NewWeatherTool(apiKey string) *WeatherTool {
    return &WeatherTool{apiKey: apiKey}
}

func (w *WeatherTool) Name() string {
    return "weather"
}

func (w *WeatherTool) Description() string {
    return "Get current weather for a location"
}

func (w *WeatherTool) Schema() *jsonschema.Schema {
    return tools.GenerateSchema[WeatherArgs]()
}

func (w *WeatherTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
    var weatherArgs WeatherArgs
    if err := json.Unmarshal(args, &weatherArgs); err != nil {
        return nil, fmt.Errorf("invalid weather arguments: %w", err)
    }
    
    // Call weather API
    weather, err := w.getWeatherData(ctx, weatherArgs.Location)
    if err != nil {
        return nil, fmt.Errorf("failed to get weather: %w", err)
    }
    
    return WeatherResult{
        Temperature: weather.Temperature,
        Condition:   weather.Condition,
    }, nil
}

func (w *WeatherTool) getWeatherData(ctx context.Context, location string) (*WeatherResult, error) {
    // Implementation details...
    return &WeatherResult{
        Temperature: "72°F",
        Condition:   "sunny",
    }, nil
}

// cmd/gateway/main.go (enhanced with tools)
func main() {
    // ... basic setup ...
    
    // Register tools
    toolRegistry := tools.NewRegistry()
    toolRegistry.Register(NewWeatherTool(os.Getenv("WEATHER_API_KEY")))
    
    // Configure router with tools
    router := router.NewRouter(logger)
    router.SetToolRegistry(toolRegistry)
    
    // ... rest of setup ...
}
```

```typescript
// Frontend handling tool calls
stream.onToolCall((toolCall) => {
  console.log(`Calling tool: ${toolCall.name}`, toolCall.args);
  // Tool execution happens on server, just show progress
  setMessages(prev => [...prev, { 
    role: 'assistant', 
    content: `🔧 Using ${toolCall.name} tool...` 
  }]);
});

stream.onToolResult((result) => {
  console.log('Tool result:', result);
  // Tool result will be incorporated into the final response
});
```

## Structured Output Generation

### Before: Vercel AI SDK

```typescript
import { openai } from '@ai-sdk/openai';
import { generateObject } from 'ai';
import { z } from 'zod';

const PersonSchema = z.object({
  name: z.string().describe('Full name'),
  age: z.number().describe('Age in years'),
  occupation: z.string().describe('Job title'),
  skills: z.array(z.string()).describe('List of skills'),
});

export default async function handler(req: Request) {
  const { prompt } = await req.json();
  
  const { object } = await generateObject({
    model: openai('gpt-4'),
    schema: PersonSchema,
    prompt,
  });
  
  return Response.json(object);
}
```

### After: Go AI SDK

```go
// internal/types/person.go
package types

type Person struct {
    Name       string   `json:"name" jsonschema:"description=Full name"`
    Age        int      `json:"age" jsonschema:"description=Age in years"`
    Occupation string   `json:"occupation" jsonschema:"description=Job title"`
    Skills     []string `json:"skills" jsonschema:"description=List of skills"`
}

// Handler using structured output
func handleGeneratePerson(w http.ResponseWriter, r *http.Request) {
    var req struct {
        Prompt string `json:"prompt"`
    }
    
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "Invalid request", http.StatusBadRequest)
        return
    }
    
    // Create structured output validator
    structured := structured.New[Person](structured.Config{
        Strict: true, // Enforce strict JSON mode
    })
    
    // Make request with structured output
    response, err := provider.Chat(r.Context(), types.ChatRequest{
        Messages: []types.Message{{
            Role: types.RoleUser,
            Content: []types.Content{{Type: "text", Data: req.Prompt}},
        }},
        Model: "gpt-4",
        ResponseFormat: &types.ResponseFormat{
            Type: "json_object",
            Schema: structured.Schema(),
        },
    })
    
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    // Validate and parse structured output
    person, err := structured.Validate(response.Messages[0].Content[0].Data.(string))
    if err != nil {
        http.Error(w, fmt.Sprintf("Validation failed: %v", err), http.StatusBadRequest)
        return
    }
    
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(person)
}
```

## Multi-Provider Routing

### Before: Vercel AI SDK (Manual Provider Selection)

```typescript
import { openai } from '@ai-sdk/openai';
import { anthropic } from '@ai-sdk/anthropic';
import { streamText } from 'ai';

export default async function handler(req: Request) {
  const { messages, provider = 'openai' } = await req.json();
  
  let model;
  switch (provider) {
    case 'openai':
      model = openai('gpt-4');
      break;
    case 'anthropic':
      model = anthropic('claude-3-sonnet-20240229');
      break;
    default:
      return new Response('Invalid provider', { status: 400 });
  }
  
  try {
    const result = await streamText({ model, messages });
    return result.toAIStreamResponse();
  } catch (error) {
    // Manual fallback logic
    if (provider === 'openai') {
      const fallbackModel = anthropic('claude-3-sonnet-20240229');
      const result = await streamText({ model: fallbackModel, messages });
      return result.toAIStreamResponse();
    }
    throw error;
  }
}
```

### After: Go AI SDK (Automatic Routing)

```yaml
# configs/routing.yaml
policies:
  default:
    models:
      - provider: openai
        model: gpt-4
        priority: 1
      - provider: anthropic  
        model: claude-3-sonnet-20240229
        priority: 2
      - provider: cohere
        model: command-r-plus
        priority: 3
    budget_usd: 0.10
    max_latency_ms: 5000
    fallback_on:
      - rate_limited
      - provider_unavailable
      - timeout
    retry_budget:
      max_attempts: 3
      base_delay: 1s
      max_delay: 10s
      jitter_percent: 0.1

  cost_optimized:
    models:
      - provider: cohere
        model: command-r
        priority: 1
      - provider: openai
        model: gpt-3.5-turbo
        priority: 2
    budget_usd: 0.01
    max_latency_ms: 3000

  high_quality:
    models:
      - provider: openai
        model: gpt-4
        priority: 1
      - provider: anthropic
        model: claude-3-opus-20240229
        priority: 2
    budget_usd: 1.00
    max_latency_ms: 10000
```

```go
// Gateway automatically handles routing based on policies
func handleChat(w http.ResponseWriter, r *http.Request) {
    var req types.ChatRequest
    // ... parse request ...
    
    // Router automatically selects provider based on policy
    decision, err := router.RouteRequest(r.Context(), req)
    if err != nil {
        // Handle routing errors (budget exceeded, no available providers, etc.)
        writeAPIError(w, err)
        return
    }
    
    // Router handles retries and fallbacks automatically
    provider := router.GetProvider(decision.Provider)
    response, err := provider.Chat(r.Context(), req)
    if err != nil {
        // Router will automatically retry with fallback providers
        writeAPIError(w, err)
        return
    }
    
    // Success - log routing decision for observability
    logger.LogRouteDecision(r.Context(), req.Metadata.RequestID, 
        decision.Provider, decision.Model, decision.Reason)
    
    json.NewEncoder(w).Encode(response)
}
```

## Authentication & Security

### Before: Vercel AI SDK (API Keys in Frontend)

```typescript
// ⚠️ INSECURE: API key exposed in frontend
const openai = new OpenAI({
  apiKey: process.env.NEXT_PUBLIC_OPENAI_API_KEY, // Exposed to browser!
});

export default function Chat() {
  const { messages, input, handleSubmit } = useChat({
    api: '/api/chat',
    headers: {
      'Authorization': `Bearer ${process.env.NEXT_PUBLIC_OPENAI_API_KEY}`,
    },
  });
  // ...
}
```

### After: Go AI SDK (Secure Token-Based Auth)

```go
// Server-side authentication endpoint
func handleAuth(w http.ResponseWriter, r *http.Request) {
    // Verify server API key (HMAC)
    if !verifyHMACAuth(r) {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    // Generate short-lived JWT for browser (10 minutes max)
    token, err := generateJWT(JWTClaims{
        TenantID: getTenantID(r),
        ExpiresAt: time.Now().Add(10 * time.Minute),
        Scope: []string{"chat", "stream"},
    })
    
    if err != nil {
        http.Error(w, "Token generation failed", http.StatusInternalServerError)
        return
    }
    
    json.NewEncoder(w).Encode(map[string]string{
        "token": token,
        "expires_in": "600", // 10 minutes
    })
}

// Gateway configuration
config := gateway.DefaultConfig()
config.Auth.HMACSecretKey = os.Getenv("HMAC_SECRET_KEY") // Server-to-server
config.Auth.JWTSecretKey = os.Getenv("JWT_SECRET_KEY")   // Browser tokens
```

```typescript
// Frontend: Secure token management
class AuthManager {
  private token: string | null = null;
  private tokenExpiry: Date | null = null;
  
  async getValidToken(): Promise<string> {
    if (!this.token || this.isTokenExpired()) {
      await this.refreshToken();
    }
    return this.token!;
  }
  
  private async refreshToken(): Promise<void> {
    // Call your backend auth endpoint (not the gateway directly)
    const response = await fetch('/api/auth/token', {
      method: 'POST',
      headers: {
        'Authorization': `Bearer ${serverApiKey}`, // Your app's API key
      },
    });
    
    const { token, expires_in } = await response.json();
    this.token = token;
    this.tokenExpiry = new Date(Date.now() + expires_in * 1000);
  }
  
  private isTokenExpired(): boolean {
    return !this.tokenExpiry || new Date() >= this.tokenExpiry;
  }
}

// Usage in React component
const authManager = new AuthManager();

const handleSubmit = async () => {
  const token = await authManager.getValidToken();
  const client = new GoAIClient({
    baseURL: process.env.NEXT_PUBLIC_GATEWAY_URL,
    apiKey: token,
  });
  
  // Make secure request...
};
```

## Error Handling

### Before: Vercel AI SDK

```typescript
try {
  const result = await streamText({
    model: openai('gpt-4'),
    messages,
  });
  return result.toAIStreamResponse();
} catch (error) {
  // Generic error handling
  console.error('AI request failed:', error);
  return new Response('Internal Server Error', { status: 500 });
}
```

### After: Go AI SDK (Structured Error Handling)

```go
// Structured error handling with specific error codes
response, err := provider.Chat(ctx, req)
if err != nil {
    if apiErr, ok := err.(*types.APIError); ok {
        switch apiErr.Code {
        case types.ErrRateLimited:
            // Handle rate limiting with retry-after
            w.Header().Set("Retry-After", fmt.Sprintf("%d", apiErr.Data["retry_after_ms"].(int)/1000))
            writeError(w, apiErr, http.StatusTooManyRequests)
            
        case types.ErrBudgetExceeded:
            // Handle budget limits
            logger.Warn("Budget exceeded", "tenant", tenantID, "budget", apiErr.Data["budget_usd"])
            writeError(w, apiErr, http.StatusForbidden)
            
        case types.ErrProviderUnavailable:
            // Provider is down - router will handle fallbacks automatically
            logger.Error("Provider unavailable", "provider", apiErr.Data["provider"])
            writeError(w, apiErr, http.StatusServiceUnavailable)
            
        case types.ErrValidationFailed:
            // Structured output validation failed
            logger.Info("Validation failed", "path", apiErr.Data["schema_path"])
            writeError(w, apiErr, http.StatusBadRequest)
            
        default:
            writeError(w, apiErr, http.StatusInternalServerError)
        }
    } else {
        // Unexpected error
        logger.Error("Unexpected error", "error", err)
        writeError(w, types.NewAPIError(types.ErrProviderUnavailable, err.Error()), 
            http.StatusInternalServerError)
    }
    return
}
```

```typescript
// Frontend error handling
stream.onError((error) => {
  switch (error.code) {
    case 'rate_limited':
      const retryAfter = error.data?.retry_after_ms || 60000;
      showMessage(`Rate limited. Try again in ${retryAfter/1000} seconds.`);
      setTimeout(() => enableRetry(), retryAfter);
      break;
      
    case 'budget_exceeded':
      showMessage('Usage budget exceeded. Please upgrade your plan.');
      break;
      
    case 'validation_failed':
      showMessage(`Invalid response format: ${error.data?.schema_path}`);
      break;
      
    case 'provider_unavailable':
      showMessage('AI service temporarily unavailable. Trying backup...');
      // Gateway will automatically retry with fallback
      break;
      
    default:
      showMessage(`Error: ${error.message}`);
  }
});
```

## Browser Integration

### CORS Configuration

```yaml
# Production gateway config
cors:
  enabled: true
  allow_origins:
    - "https://your-app.com"
    - "https://staging.your-app.com"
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
  max_age: 86400  # 24 hours
```

```typescript
// Frontend CORS handling
const client = new GoAIClient({
  baseURL: 'https://your-gateway.com',
  apiKey: await getJWTToken(),
  headers: {
    'X-Event-Stream-Version': '1', // Specify SSE format version
  },
});

// Handle CORS errors
try {
  const stream = await client.stream(request);
} catch (error) {
  if (error.message.includes('CORS')) {
    console.error('CORS error - check gateway allowlist configuration');
    showMessage('Connection blocked. Please contact support.');
  }
}
```

This migration guide provides practical examples for the most common patterns. For more specific use cases, refer to the examples in the `examples/` directory and the full API documentation.