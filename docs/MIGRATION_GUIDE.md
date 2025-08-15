# Migration Guide: Common Patterns

This guide provides step-by-step migration instructions for common Vercel AI SDK patterns to Go AI SDK equivalents.

## Table of Contents

1. [Migration Strategy](#migration-strategy)
2. [Basic Chat Migration](#basic-chat-migration)
3. [Tool System Migration](#tool-system-migration)
4. [Structured Output Migration](#structured-output-migration)
5. [Authentication Migration](#authentication-migration)
6. [Error Handling Migration](#error-handling-migration)
7. [Deployment Migration](#deployment-migration)
8. [Testing Migration](#testing-migration)

## Migration Strategy

### Phase 1: Assessment (1-2 days)
1. **Inventory Current Usage**
   - List all Vercel AI SDK features in use
   - Identify custom tools and their schemas
   - Document authentication patterns
   - Map error handling logic

2. **Plan Architecture**
   - Decide on SDK-only vs Gateway deployment
   - Plan authentication strategy (HMAC + JWT)
   - Design tool migration approach
   - Plan gradual rollout strategy

### Phase 2: Backend Migration (3-5 days)
1. **Set up Go AI SDK**
   - Install and configure providers
   - Migrate tools to Go structs
   - Set up routing policies
   - Configure observability

2. **Deploy Gateway (Optional)**
   - Configure CORS for frontend
   - Set up authentication endpoints
   - Configure rate limiting
   - Set up monitoring

### Phase 3: Frontend Migration (2-3 days)
1. **Replace API Calls**
   - Switch from Vercel AI SDK to SSE client
   - Update authentication to JWT
   - Handle new error formats
   - Test streaming behavior

### Phase 4: Testing & Rollout (2-3 days)
1. **Comprehensive Testing**
   - Test all migrated features
   - Validate error handling
   - Performance testing
   - Security validation

2. **Gradual Rollout**
   - Feature flags for gradual migration
   - Monitor metrics and errors
   - Rollback plan if needed

## Basic Chat Migration

### Before: Vercel AI SDK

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

### After: Go AI SDK

#### Step 1: Set up Go Gateway

```go
// cmd/gateway/main.go
package main

import (
    "context"
    "log/slog"
    "os"
    
    "github.com/example/go-ai-sdk/internal/gateway"
    "github.com/example/go-ai-sdk/internal/provider/openai"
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
    
    // Register providers
    providers := map[string]provider.Provider{
        "openai": openai.NewProvider(os.Getenv("OPENAI_API_KEY")),
    }
    
    // Create and start server
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
    server := gateway.NewServer(config, providers, logger)
    
    if err := gateway.RunWithGracefulShutdown(server, logger); err != nil {
        logger.Error("Server failed", "error", err)
        os.Exit(1)
    }
}
```

#### Step 2: Create Authentication Endpoint

```go
// internal/auth/jwt.go
func GenerateJWT(tenantID string, secretKey []byte) (string, error) {
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
        "tenant_id": tenantID,
        "exp":       time.Now().Add(10 * time.Minute).Unix(),
        "iat":       time.Now().Unix(),
        "scope":     []string{"chat", "stream"},
    })
    
    return token.SignedString(secretKey)
}

// pages/api/auth/token.ts (Next.js backend)
export default async function handler(req: NextApiRequest, res: NextApiResponse) {
  // Verify your app's authentication
  const user = await verifyUserAuth(req);
  if (!user) {
    return res.status(401).json({ error: 'Unauthorized' });
  }
  
  // Call your Go service to generate JWT
  const response = await fetch('http://your-go-service/auth/token', {
    method: 'POST',
    headers: {
      'Authorization': `HMAC ${generateHMACAuth()}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ tenant_id: user.tenantId }),
  });
  
  const { token, expires_in } = await response.json();
  res.json({ token, expires_in });
}
```

#### Step 3: Update Frontend

```typescript
// lib/ai-client.ts
export class GoAIClient {
  constructor(private config: { baseURL: string; getToken: () => Promise<string> }) {}
  
  async stream(request: ChatRequest): Promise<ChatStream> {
    const token = await this.config.getToken();
    
    const response = await fetch(`${this.config.baseURL}/v1/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${token}`,
        'X-Event-Stream-Version': '1',
      },
      body: JSON.stringify(request),
    });
    
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}: ${response.statusText}`);
    }
    
    return new ChatStream(response);
  }
}

class ChatStream {
  private eventSource: EventSource | null = null;
  private callbacks: {
    onToken?: (token: string) => void;
    onDone?: (usage: any) => void;
    onError?: (error: any) => void;
  } = {};
  
  constructor(private response: Response) {
    this.setupEventSource();
  }
  
  private setupEventSource() {
    const reader = this.response.body?.getReader();
    if (!reader) throw new Error('No response body');
    
    const decoder = new TextDecoder();
    
    const processStream = async () => {
      try {
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          
          const chunk = decoder.decode(value);
          const lines = chunk.split('\n');
          
          for (const line of lines) {
            if (line.startsWith('data: ')) {
              const data = JSON.parse(line.slice(6));
              this.handleEvent(data);
            }
          }
        }
      } catch (error) {
        this.callbacks.onError?.(error);
      }
    };
    
    processStream();
  }
  
  private handleEvent(event: any) {
    switch (event.type) {
      case 'token':
        this.callbacks.onToken?.(event.data.delta);
        break;
      case 'done':
        this.callbacks.onDone?.(event.data);
        break;
      case 'error':
        this.callbacks.onError?.(event.data);
        break;
    }
  }
  
  onToken(callback: (token: string) => void) {
    this.callbacks.onToken = callback;
    return this;
  }
  
  onDone(callback: (usage: any) => void) {
    this.callbacks.onDone = callback;
    return this;
  }
  
  onError(callback: (error: any) => void) {
    this.callbacks.onError = callback;
    return this;
  }
}

// components/Chat.tsx
import { useState, useCallback } from 'react';
import { GoAIClient } from '../lib/ai-client';

export default function Chat() {
  const [messages, setMessages] = useState([]);
  const [input, setInput] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  
  const client = new GoAIClient({
    baseURL: process.env.NEXT_PUBLIC_GATEWAY_URL!,
    getToken: async () => {
      const response = await fetch('/api/auth/token', { method: 'POST' });
      const { token } = await response.json();
      return token;
    },
  });
  
  const handleSubmit = useCallback(async (e: React.FormEvent) => {
    e.preventDefault();
    if (!input.trim() || isLoading) return;
    
    const newMessages = [...messages, { role: 'user', content: input }];
    setMessages(newMessages);
    setInput('');
    setIsLoading(true);
    
    try {
      let assistantMessage = '';
      
      const stream = await client.stream({
        messages: newMessages.map(m => ({
          role: m.role,
          content: [{ type: 'text', data: m.content }]
        })),
        model: 'gpt-4',
        temperature: 0.7,
        max_tokens: 1000,
      });
      
      stream
        .onToken((token) => {
          assistantMessage += token;
          setMessages([...newMessages, { role: 'assistant', content: assistantMessage }]);
        })
        .onDone((usage) => {
          setIsLoading(false);
          console.log('Usage:', usage);
        })
        .onError((error) => {
          setIsLoading(false);
          console.error('Stream error:', error);
          // Handle error appropriately
        });
        
    } catch (error) {
      setIsLoading(false);
      console.error('Request failed:', error);
    }
  }, [input, messages, isLoading]);
  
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

## Tool System Migration

### Before: Vercel AI SDK

```typescript
import { tool } from 'ai';
import { z } from 'zod';

const weatherTool = tool({
  description: 'Get weather for a location',
  parameters: z.object({
    location: z.string().describe('The city and state'),
  }),
  execute: async ({ location }) => {
    const weather = await getWeatherData(location);
    return { temperature: weather.temp, condition: weather.condition };
  },
});

const searchTool = tool({
  description: 'Search the web',
  parameters: z.object({
    query: z.string().describe('Search query'),
  }),
  execute: async ({ query }) => {
    const results = await searchWeb(query);
    return { results: results.slice(0, 5) };
  },
});

const { text } = await generateText({
  model: openai('gpt-4'),
  tools: { weather: weatherTool, search: searchTool },
  prompt: userMessage,
});
```

### After: Go AI SDK

#### Step 1: Define Tools as Go Structs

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
    Location string `json:"location" jsonschema:"description=The city and state"`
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
    return "Get weather for a location"
}

func (w *WeatherTool) Schema() *jsonschema.Schema {
    return tools.GenerateSchema[WeatherArgs]()
}

func (w *WeatherTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
    var weatherArgs WeatherArgs
    if err := json.Unmarshal(args, &weatherArgs); err != nil {
        return nil, fmt.Errorf("invalid weather arguments: %w", err)
    }
    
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

// internal/tools/search.go
type SearchArgs struct {
    Query string `json:"query" jsonschema:"description=Search query"`
}

type SearchResult struct {
    Results []SearchItem `json:"results"`
}

type SearchItem struct {
    Title   string `json:"title"`
    URL     string `json:"url"`
    Snippet string `json:"snippet"`
}

type SearchTool struct {
    apiKey string
}

func NewSearchTool(apiKey string) *SearchTool {
    return &SearchTool{apiKey: apiKey}
}

func (s *SearchTool) Name() string {
    return "search"
}

func (s *SearchTool) Description() string {
    return "Search the web"
}

func (s *SearchTool) Schema() *jsonschema.Schema {
    return tools.GenerateSchema[SearchArgs]()
}

func (s *SearchTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
    var searchArgs SearchArgs
    if err := json.Unmarshal(args, &searchArgs); err != nil {
        return nil, fmt.Errorf("invalid search arguments: %w", err)
    }
    
    results, err := s.searchWeb(ctx, searchArgs.Query)
    if err != nil {
        return nil, fmt.Errorf("search failed: %w", err)
    }
    
    return SearchResult{Results: results[:5]}, nil
}

func (s *SearchTool) searchWeb(ctx context.Context, query string) ([]SearchItem, error) {
    // Implementation details...
    return []SearchItem{
        {Title: "Example", URL: "https://example.com", Snippet: "Example snippet"},
    }, nil
}
```

#### Step 2: Register Tools in Gateway

```go
// cmd/gateway/main.go (enhanced with tools)
func main() {
    // ... basic setup ...
    
    // Register tools
    toolRegistry := tools.NewRegistry()
    toolRegistry.Register(NewWeatherTool(os.Getenv("WEATHER_API_KEY")))
    toolRegistry.Register(NewSearchTool(os.Getenv("SEARCH_API_KEY")))
    
    // Configure router with tools
    router := router.NewRouter(logger)
    router.SetToolRegistry(toolRegistry)
    
    // ... rest of setup ...
}
```

#### Step 3: Handle Tool Calls in Frontend

```typescript
// Enhanced client to handle tool calls
stream
  .onToken((token) => {
    assistantMessage += token;
    setMessages([...newMessages, { role: 'assistant', content: assistantMessage }]);
  })
  .onToolCall((toolCall) => {
    console.log(`Calling tool: ${toolCall.name}`, toolCall.args);
    // Show tool execution in UI
    setMessages(prev => [...prev, { 
      role: 'assistant', 
      content: `🔧 Using ${toolCall.name} tool...`,
      type: 'tool_call'
    }]);
  })
  .onToolResult((result) => {
    console.log('Tool result:', result);
    // Tool result will be incorporated into the final response
  })
  .onDone((usage) => {
    setIsLoading(false);
    console.log('Usage:', usage);
  });
```

## Structured Output Migration

### Before: Vercel AI SDK

```typescript
import { generateObject } from 'ai';
import { z } from 'zod';

const PersonSchema = z.object({
  name: z.string().describe('Full name'),
  age: z.number().describe('Age in years'),
  occupation: z.string().describe('Job title'),
  skills: z.array(z.string()).describe('List of skills'),
});

const { object } = await generateObject({
  model: openai('gpt-4'),
  schema: PersonSchema,
  prompt: 'Generate a person profile',
});

console.log(object); // Typed as PersonSchema
```

### After: Go AI SDK

#### Step 1: Define Go Struct

```go
// internal/types/person.go
package types

type Person struct {
    Name       string   `json:"name" jsonschema:"description=Full name"`
    Age        int      `json:"age" jsonschema:"description=Age in years"`
    Occupation string   `json:"occupation" jsonschema:"description=Job title"`
    Skills     []string `json:"skills" jsonschema:"description=List of skills"`
}
```

#### Step 2: Use Structured Output in Go

```go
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
        JSONMode: true,
        ResponseFormat: map[string]interface{}{
            "type": "json_object",
            "schema": structured.Schema(),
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

#### Step 3: Use from Frontend

```typescript
// Frontend usage
const generatePerson = async (prompt: string) => {
  const token = await getJWTToken();
  
  const response = await fetch(`${gatewayURL}/v1/chat`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify({
      messages: [
        {
          role: 'user',
          content: [{ type: 'text', data: prompt }]
        }
      ],
      model: 'gpt-4',
      json_mode: true,
      response_format: {
        type: 'json_object',
        schema: {
          type: 'object',
          properties: {
            name: { type: 'string', description: 'Full name' },
            age: { type: 'number', description: 'Age in years' },
            occupation: { type: 'string', description: 'Job title' },
            skills: { 
              type: 'array', 
              items: { type: 'string' },
              description: 'List of skills'
            }
          },
          required: ['name', 'age', 'occupation', 'skills']
        }
      }
    }),
  });
  
  const result = await response.json();
  const person = JSON.parse(result.messages[0].content[0].data);
  return person; // Typed as Person in TypeScript
};
```

## Authentication Migration

### Before: Vercel AI SDK (Insecure)

```typescript
// ⚠️ INSECURE: API key exposed in frontend
const openai = new OpenAI({
  apiKey: process.env.NEXT_PUBLIC_OPENAI_API_KEY, // Exposed to browser!
});
```

### After: Go AI SDK (Secure)

#### Step 1: Server-Side Authentication Service

```go
// internal/auth/service.go
type AuthService struct {
    hmacKey   []byte
    jwtKey    []byte
    tenants   map[string]*TenantConfig
}

type TenantConfig struct {
    ID       string
    APIKeys  map[string]string // provider -> key
    Quotas   QuotaConfig
}

func (a *AuthService) GenerateJWT(tenantID string) (string, error) {
    claims := jwt.MapClaims{
        "tenant_id": tenantID,
        "exp":       time.Now().Add(10 * time.Minute).Unix(),
        "iat":       time.Now().Unix(),
        "scope":     []string{"chat", "stream"},
    }
    
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(a.jwtKey)
}

func (a *AuthService) VerifyHMAC(r *http.Request) (*TenantConfig, error) {
    // HMAC verification logic
    authHeader := r.Header.Get("Authorization")
    if !strings.HasPrefix(authHeader, "HMAC-SHA256") {
        return nil, errors.New("invalid auth header")
    }
    
    // Parse and verify HMAC signature
    // Return tenant config if valid
    return a.tenants["tenant123"], nil
}
```

#### Step 2: Frontend Token Management

```typescript
// lib/auth.ts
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
        'Authorization': `Bearer ${process.env.SERVER_API_KEY}`, // Your app's API key
      },
    });
    
    if (!response.ok) {
      throw new Error('Failed to refresh token');
    }
    
    const { token, expires_in } = await response.json();
    this.token = token;
    this.tokenExpiry = new Date(Date.now() + expires_in * 1000);
  }
  
  private isTokenExpired(): boolean {
    return !this.tokenExpiry || new Date() >= this.tokenExpiry;
  }
}

export const authManager = new AuthManager();
```

## Error Handling Migration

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

### After: Go AI SDK

#### Step 1: Structured Error Handling in Go

```go
// internal/errors/handler.go
func HandleAPIError(w http.ResponseWriter, err error, logger *slog.Logger) {
    if apiErr, ok := err.(*types.APIError); ok {
        switch apiErr.Code {
        case types.ErrRateLimited:
            retryAfter := apiErr.Data["retry_after_ms"].(int) / 1000
            w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
            writeError(w, apiErr, http.StatusTooManyRequests)
            
        case types.ErrBudgetExceeded:
            logger.Warn("Budget exceeded", 
                "tenant", apiErr.Data["tenant_id"],
                "budget", apiErr.Data["budget_usd"])
            writeError(w, apiErr, http.StatusForbidden)
            
        case types.ErrProviderUnavailable:
            logger.Error("Provider unavailable", 
                "provider", apiErr.Data["provider"])
            writeError(w, apiErr, http.StatusServiceUnavailable)
            
        case types.ErrValidationFailed:
            logger.Info("Validation failed", 
                "path", apiErr.Data["schema_path"])
            writeError(w, apiErr, http.StatusBadRequest)
            
        default:
            writeError(w, apiErr, http.StatusInternalServerError)
        }
    } else {
        logger.Error("Unexpected error", "error", err)
        writeError(w, types.NewAPIError(types.ErrProviderUnavailable, err.Error()), 
            http.StatusInternalServerError)
    }
}

func writeError(w http.ResponseWriter, err *types.APIError, status int) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    json.NewEncoder(w).Encode(err)
}
```

#### Step 2: Frontend Error Handling

```typescript
// lib/error-handler.ts
export class APIError extends Error {
  constructor(
    public code: string,
    message: string,
    public data?: any,
    public temporary: boolean = false
  ) {
    super(message);
    this.name = 'APIError';
  }
}

export function handleStreamError(error: any, onRetry?: () => void) {
  if (error.code) {
    switch (error.code) {
      case 'rate_limited':
        const retryAfter = error.data?.retry_after_ms || 60000;
        showMessage(`Rate limited. Retrying in ${retryAfter/1000} seconds.`);
        if (onRetry) {
          setTimeout(onRetry, retryAfter);
        }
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
  } else {
    showMessage('An unexpected error occurred. Please try again.');
  }
}

// Usage in components
stream
  .onError((error) => {
    handleStreamError(error, () => {
      // Retry logic
      handleSubmit();
    });
  });
```

## Deployment Migration

### Before: Vercel AI SDK (Vercel Deployment)

```json
// vercel.json
{
  "functions": {
    "pages/api/chat.ts": {
      "runtime": "nodejs18.x"
    }
  },
  "env": {
    "OPENAI_API_KEY": "@openai-api-key"
  }
}
```

### After: Go AI SDK (Multi-Platform)

#### Option 1: DigitalOcean App Platform

```yaml
# .do/app.yaml
name: go-ai-gateway
services:
- name: gateway
  source_dir: /
  github:
    repo: your-org/go-ai-sdk
    branch: main
  run_command: ./gateway
  environment_slug: go
  instance_count: 2
  instance_size_slug: basic-xxs
  envs:
  - key: OPENAI_API_KEY
    scope: RUN_TIME
    type: SECRET
  - key: ANTHROPIC_API_KEY
    scope: RUN_TIME
    type: SECRET
  - key: HMAC_SECRET_KEY
    scope: RUN_TIME
    type: SECRET
  - key: JWT_SECRET_KEY
    scope: RUN_TIME
    type: SECRET
  - key: PORT
    scope: RUN_TIME
    value: "8080"
  health_check:
    http_path: /ready
```

#### Option 2: Railway

```toml
# railway.toml
[build]
builder = "NIXPACKS"

[deploy]
healthcheckPath = "/ready"
healthcheckTimeout = 30
restartPolicyType = "ON_FAILURE"

[[deploy.environmentVariables]]
name = "PORT"
value = "8080"
```

#### Option 3: Docker

```dockerfile
# Dockerfile
FROM golang:1.23-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o gateway cmd/gateway/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/

COPY --from=builder /app/gateway .
COPY --from=builder /app/configs ./configs

EXPOSE 8080
CMD ["./gateway"]
```

## Testing Migration

### Before: Vercel AI SDK Testing

```typescript
// Limited testing options
import { openai } from '@ai-sdk/openai';
import { generateText } from 'ai';

describe('AI Chat', () => {
  it('should generate text', async () => {
    const result = await generateText({
      model: openai('gpt-3.5-turbo'),
      prompt: 'Hello',
    });
    
    expect(result.text).toBeTruthy();
  });
});
```

### After: Go AI SDK Testing

#### Step 1: Unit Tests

```go
// internal/provider/openai/adapter_test.go
func TestOpenAIAdapter_Chat(t *testing.T) {
    tests := []struct {
        name     string
        request  types.ChatRequest
        expected string
        wantErr  bool
    }{
        {
            name: "basic chat",
            request: types.ChatRequest{
                Messages: []types.Message{{
                    Role: types.RoleUser,
                    Content: []types.Content{{Type: "text", Data: "Hello"}},
                }},
                Model: "gpt-3.5-turbo",
            },
            wantErr: false,
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            provider := NewProvider("test-key")
            response, err := provider.Chat(context.Background(), tt.request)
            
            if tt.wantErr {
                assert.Error(t, err)
            } else {
                assert.NoError(t, err)
                assert.NotNil(t, response)
            }
        })
    }
}
```

#### Step 2: Integration Tests

```go
// tests/integration/gateway_test.go
func TestGateway_ChatEndpoint(t *testing.T) {
    // Set up test server
    config := gateway.DefaultConfig()
    server := gateway.NewServer(config, testProviders, testLogger)
    
    // Test request
    reqBody := types.ChatRequest{
        Messages: []types.Message{{
            Role: types.RoleUser,
            Content: []types.Content{{Type: "text", Data: "Hello"}},
        }},
        Model: "gpt-3.5-turbo",
    }
    
    body, _ := json.Marshal(reqBody)
    req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Authorization", "Bearer "+testJWT)
    
    w := httptest.NewRecorder()
    server.ServeHTTP(w, req)
    
    assert.Equal(t, http.StatusOK, w.Code)
    
    var response types.ChatResponse
    err := json.Unmarshal(w.Body.Bytes(), &response)
    assert.NoError(t, err)
    assert.NotEmpty(t, response.Messages)
}
```

#### Step 3: End-to-End Tests

```typescript
// tests/e2e/chat.test.ts
import { GoAIClient } from '../lib/ai-client';

describe('Go AI SDK E2E', () => {
  let client: GoAIClient;
  
  beforeAll(async () => {
    client = new GoAIClient({
      baseURL: process.env.TEST_GATEWAY_URL!,
      getToken: async () => {
        // Get test JWT token
        return process.env.TEST_JWT_TOKEN!;
      },
    });
  });
  
  it('should handle basic chat', async () => {
    const response = await client.chat({
      messages: [
        { role: 'user', content: [{ type: 'text', data: 'Hello' }] }
      ],
      model: 'gpt-3.5-turbo',
    });
    
    expect(response.messages).toHaveLength(2);
    expect(response.messages[1].role).toBe('assistant');
  });
  
  it('should handle streaming', async () => {
    const tokens: string[] = [];
    
    const stream = await client.stream({
      messages: [
        { role: 'user', content: [{ type: 'text', data: 'Count to 5' }] }
      ],
      model: 'gpt-3.5-turbo',
    });
    
    await new Promise<void>((resolve) => {
      stream
        .onToken((token) => {
          tokens.push(token);
        })
        .onDone(() => {
          resolve();
        });
    });
    
    expect(tokens.length).toBeGreaterThan(0);
  });
});
```

## Migration Checklist

### Pre-Migration
- [ ] Audit current Vercel AI SDK usage
- [ ] Identify all tools and their schemas
- [ ] Document authentication patterns
- [ ] Plan deployment strategy
- [ ] Set up monitoring and alerting

### Backend Migration
- [ ] Set up Go AI SDK project
- [ ] Configure providers (OpenAI, Anthropic, etc.)
- [ ] Migrate tools to Go structs
- [ ] Set up routing policies
- [ ] Configure authentication (HMAC + JWT)
- [ ] Set up observability (Prometheus + OpenTelemetry)
- [ ] Deploy gateway service
- [ ] Configure CORS for frontend

### Frontend Migration
- [ ] Create TypeScript SSE client
- [ ] Update authentication to JWT
- [ ] Replace Vercel AI SDK calls
- [ ] Update error handling
- [ ] Test streaming behavior
- [ ] Update tool call handling

### Testing & Validation
- [ ] Unit tests for all components
- [ ] Integration tests for API endpoints
- [ ] End-to-end tests for user flows
- [ ] Performance testing
- [ ] Security validation
- [ ] Load testing

### Deployment & Monitoring
- [ ] Deploy to staging environment
- [ ] Configure monitoring dashboards
- [ ] Set up alerting rules
- [ ] Test rollback procedures
- [ ] Gradual production rollout
- [ ] Monitor metrics and errors

This migration guide provides a comprehensive approach to moving from Vercel AI SDK to Go AI SDK while maintaining functionality and improving security, observability, and performance.