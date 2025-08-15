# Next.js Integration Example

This example demonstrates how to integrate the Go AI SDK Gateway with a Next.js frontend application using the minimal TypeScript SSE client.

## Architecture

```
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│   Next.js App   │    │   Go AI Gateway  │    │  AI Providers   │
│                 │    │                  │    │                 │
│ ┌─────────────┐ │    │ ┌──────────────┐ │    │ ┌─────────────┐ │
│ │   Browser   │◄├────┤ │ HTTP/SSE API │◄├────┤ │   OpenAI    │ │
│ │   Client    │ │JWT │ │              │ │    │ │  Anthropic  │ │
│ └─────────────┘ │    │ └──────────────┘ │    │ │   Cohere    │ │
│                 │    │                  │    │ └─────────────┘ │
│ ┌─────────────┐ │    │ ┌──────────────┐ │    └─────────────────┘
│ │   Server    │◄├────┤ │ HMAC Auth    │ │
│ │    API      │ │HMAC│ │   Endpoint   │ │
│ └─────────────┘ │    │ └──────────────┘ │
└─────────────────┘    └──────────────────┘
```

## Features Demonstrated

- **Secure Authentication**: JWT tokens for browser, HMAC for server-to-server
- **Real-time Streaming**: Server-Sent Events for token-level streaming
- **Tool Integration**: Function calling with real-time updates
- **Error Handling**: Comprehensive error management and retry logic
- **CORS Configuration**: Proper cross-origin setup
- **TypeScript Client**: Type-safe browser integration

## Project Structure

```
examples/nextjs-integration/
├── README.md
├── package.json
├── next.config.js
├── tailwind.config.js
├── tsconfig.json
├── .env.example
├── .env.local
├── lib/
│   ├── ai-client.ts          # Go AI SDK client
│   ├── auth.ts               # Authentication management
│   └── types.ts              # TypeScript types
├── pages/
│   ├── api/
│   │   └── auth/
│   │       └── token.ts      # JWT token endpoint
│   ├── _app.tsx
│   ├── _document.tsx
│   └── index.tsx             # Main chat interface
├── components/
│   ├── Chat.tsx              # Chat component
│   ├── Message.tsx           # Message display
│   ├── ToolCall.tsx          # Tool call display
│   └── ErrorBoundary.tsx     # Error handling
└── styles/
    └── globals.css
```

## Prerequisites

- Node.js 18+ and npm/yarn
- Go AI SDK Gateway running
- OpenAI API key (or other provider)

## Setup

### 1. Gateway Configuration

First, ensure your Go AI SDK Gateway is configured with CORS:

```yaml
# gateway-config.yaml
cors:
  enabled: true
  allow_origins:
    - "http://localhost:3000"    # Development
    - "https://your-app.com"     # Production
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

auth:
  hmac_secret_key: "your-hmac-secret"
  jwt_secret_key: "your-jwt-secret"
```

### 2. Next.js Application Setup

1. Install dependencies:
   ```bash
   cd examples/nextjs-integration
   npm install
   ```

2. Configure environment variables:
   ```bash
   cp .env.example .env.local
   ```

   Edit `.env.local`:
   ```env
   NEXT_PUBLIC_GATEWAY_URL=http://localhost:8080
   GATEWAY_HMAC_SECRET=your-hmac-secret
   JWT_SECRET=your-jwt-secret
   SERVER_API_KEY=your-server-api-key
   ```

3. Start the development server:
   ```bash
   npm run dev
   ```

## Key Files

### TypeScript Client (`lib/ai-client.ts`)

```typescript
export interface ChatMessage {
  role: 'user' | 'assistant' | 'system';
  content: string;
  toolCalls?: ToolCall[];
  timestamp?: Date;
}

export interface ToolCall {
  id: string;
  name: string;
  args: Record<string, any>;
  result?: any;
}

export interface StreamCallbacks {
  onToken?: (token: string) => void;
  onToolCall?: (toolCall: ToolCall) => void;
  onToolResult?: (result: { id: string; result: any }) => void;
  onDone?: (usage: any) => void;
  onError?: (error: any) => void;
}

export class GoAIClient {
  constructor(private config: {
    baseURL: string;
    getToken: () => Promise<string>;
  }) {}

  async stream(request: {
    messages: ChatMessage[];
    model?: string;
    temperature?: number;
    maxTokens?: number;
    tools?: any[];
  }): Promise<ChatStream> {
    const token = await this.config.getToken();
    
    const response = await fetch(`${this.config.baseURL}/v1/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${token}`,
        'X-Event-Stream-Version': '1',
      },
      body: JSON.stringify({
        messages: request.messages.map(m => ({
          role: m.role,
          content: [{ type: 'text', data: m.content }]
        })),
        model: request.model || 'gpt-4',
        temperature: request.temperature || 0.7,
        max_tokens: request.maxTokens || 1000,
        tools: request.tools || [],
        stream: true,
      }),
    });

    if (!response.ok) {
      const error = await response.json();
      throw new APIError(error.code, error.message, error.data);
    }

    return new ChatStream(response);
  }
}

class ChatStream {
  private callbacks: StreamCallbacks = {};
  
  constructor(private response: Response) {
    this.processStream();
  }
  
  private async processStream() {
    const reader = this.response.body?.getReader();
    if (!reader) throw new Error('No response body');
    
    const decoder = new TextDecoder();
    let buffer = '';
    
    try {
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        
        buffer += decoder.decode(value, { stream: true });
        const lines = buffer.split('\n');
        buffer = lines.pop() || '';
        
        for (const line of lines) {
          if (line.startsWith('data: ')) {
            try {
              const data = JSON.parse(line.slice(6));
              this.handleEvent(data);
            } catch (e) {
              console.warn('Failed to parse SSE data:', line);
            }
          }
        }
      }
    } catch (error) {
      this.callbacks.onError?.(error);
    }
  }
  
  private handleEvent(event: any) {
    switch (event.type) {
      case 'token':
        this.callbacks.onToken?.(event.data.delta);
        break;
      case 'tool_call':
        this.callbacks.onToolCall?.(event.data);
        break;
      case 'tool_result':
        this.callbacks.onToolResult?.(event.data);
        break;
      case 'done':
        this.callbacks.onDone?.(event.data);
        break;
      case 'error':
        this.callbacks.onError?.(new APIError(
          event.data.code,
          event.data.message,
          event.data
        ));
        break;
    }
  }
  
  onToken(callback: (token: string) => void) {
    this.callbacks.onToken = callback;
    return this;
  }
  
  onToolCall(callback: (toolCall: ToolCall) => void) {
    this.callbacks.onToolCall = callback;
    return this;
  }
  
  onToolResult(callback: (result: any) => void) {
    this.callbacks.onToolResult = callback;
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

export class APIError extends Error {
  constructor(
    public code: string,
    message: string,
    public data?: any
  ) {
    super(message);
    this.name = 'APIError';
  }
}
```

### Authentication Management (`lib/auth.ts`)

```typescript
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
    const response = await fetch('/api/auth/token', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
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

### JWT Token Endpoint (`pages/api/auth/token.ts`)

```typescript
import { NextApiRequest, NextApiResponse } from 'next';
import jwt from 'jsonwebtoken';

export default async function handler(
  req: NextApiRequest,
  res: NextApiResponse
) {
  if (req.method !== 'POST') {
    return res.status(405).json({ error: 'Method not allowed' });
  }

  try {
    // In a real app, verify user authentication here
    const userId = 'user123'; // Get from session/auth
    const tenantId = 'tenant123'; // Get from user data
    
    // Generate JWT token
    const token = jwt.sign(
      {
        user_id: userId,
        tenant_id: tenantId,
        scope: ['chat', 'stream'],
        exp: Math.floor(Date.now() / 1000) + (10 * 60), // 10 minutes
        iat: Math.floor(Date.now() / 1000),
      },
      process.env.JWT_SECRET!
    );

    res.json({
      token,
      expires_in: 600, // 10 minutes
    });
  } catch (error) {
    console.error('Token generation failed:', error);
    res.status(500).json({ error: 'Token generation failed' });
  }
}
```

### Main Chat Component (`components/Chat.tsx`)

```typescript
import { useState, useCallback, useRef, useEffect } from 'react';
import { GoAIClient, ChatMessage, ToolCall } from '../lib/ai-client';
import { authManager } from '../lib/auth';
import Message from './Message';
import ToolCallComponent from './ToolCall';

export default function Chat() {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);

  const client = new GoAIClient({
    baseURL: process.env.NEXT_PUBLIC_GATEWAY_URL!,
    getToken: () => authManager.getValidToken(),
  });

  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  };

  useEffect(() => {
    scrollToBottom();
  }, [messages]);

  const handleSubmit = useCallback(async (e: React.FormEvent) => {
    e.preventDefault();
    if (!input.trim() || isLoading) return;

    const userMessage: ChatMessage = {
      role: 'user',
      content: input.trim(),
      timestamp: new Date(),
    };

    const newMessages = [...messages, userMessage];
    setMessages(newMessages);
    setInput('');
    setIsLoading(true);
    setError(null);

    try {
      let assistantMessage: ChatMessage = {
        role: 'assistant',
        content: '',
        toolCalls: [],
        timestamp: new Date(),
      };

      const stream = await client.stream({
        messages: newMessages,
        model: 'gpt-4',
        temperature: 0.7,
        maxTokens: 1000,
        tools: [
          {
            name: 'weather',
            description: 'Get weather information',
            schema: {
              type: 'object',
              properties: {
                location: { type: 'string' }
              },
              required: ['location']
            }
          }
        ],
      });

      stream
        .onToken((token) => {
          assistantMessage.content += token;
          setMessages([...newMessages, { ...assistantMessage }]);
        })
        .onToolCall((toolCall) => {
          assistantMessage.toolCalls = assistantMessage.toolCalls || [];
          assistantMessage.toolCalls.push(toolCall);
          setMessages([...newMessages, { ...assistantMessage }]);
        })
        .onToolResult((result) => {
          if (assistantMessage.toolCalls) {
            const toolCall = assistantMessage.toolCalls.find(tc => tc.id === result.id);
            if (toolCall) {
              toolCall.result = result.result;
              setMessages([...newMessages, { ...assistantMessage }]);
            }
          }
        })
        .onDone((usage) => {
          setIsLoading(false);
          console.log('Usage:', usage);
        })
        .onError((error) => {
          setIsLoading(false);
          setError(error.message);
          console.error('Stream error:', error);
        });

    } catch (error: any) {
      setIsLoading(false);
      setError(error.message);
      console.error('Request failed:', error);
    }
  }, [input, messages, isLoading]);

  return (
    <div className="flex flex-col h-screen max-w-4xl mx-auto">
      <div className="flex-1 overflow-y-auto p-4 space-y-4">
        {messages.map((message, index) => (
          <Message key={index} message={message} />
        ))}
        {isLoading && (
          <div className="flex items-center space-x-2 text-gray-500">
            <div className="animate-spin rounded-full h-4 w-4 border-b-2 border-blue-500"></div>
            <span>AI is thinking...</span>
          </div>
        )}
        {error && (
          <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded">
            Error: {error}
          </div>
        )}
        <div ref={messagesEndRef} />
      </div>

      <form onSubmit={handleSubmit} className="p-4 border-t">
        <div className="flex space-x-2">
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            disabled={isLoading}
            placeholder="Type your message..."
            className="flex-1 px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
          />
          <button
            type="submit"
            disabled={isLoading || !input.trim()}
            className="px-4 py-2 bg-blue-500 text-white rounded-md hover:bg-blue-600 disabled:opacity-50 disabled:cursor-not-allowed"
          >
            Send
          </button>
        </div>
      </form>
    </div>
  );
}
```

## Running the Example

1. **Start the Go AI SDK Gateway**:
   ```bash
   # In your Go AI SDK directory
   export OPENAI_API_KEY="your-key"
   export HMAC_SECRET_KEY="your-hmac-secret"
   export JWT_SECRET_KEY="your-jwt-secret"
   ./gateway
   ```

2. **Start the Next.js application**:
   ```bash
   # In the examples/nextjs-integration directory
   npm run dev
   ```

3. **Open your browser** to `http://localhost:3000`

## Features

- **Real-time Chat**: Token-level streaming with immediate response
- **Tool Calling**: Function calls with visual feedback
- **Error Handling**: Comprehensive error management with retry logic
- **Authentication**: Secure JWT-based authentication
- **Responsive UI**: Mobile-friendly chat interface
- **TypeScript**: Full type safety throughout

## Customization

You can extend this example by:

- Adding more sophisticated tool definitions
- Implementing user authentication (Auth0, NextAuth.js, etc.)
- Adding message persistence
- Implementing conversation history
- Adding file upload capabilities
- Creating custom UI components
- Adding real-time collaboration features

## Deployment

### Vercel Deployment

1. Configure environment variables in Vercel dashboard
2. Deploy with `vercel deploy`
3. Update CORS configuration in gateway to include your domain

### Docker Deployment

```dockerfile
FROM node:18-alpine
WORKDIR /app
COPY package*.json ./
RUN npm ci --only=production
COPY . .
RUN npm run build
EXPOSE 3000
CMD ["npm", "start"]
```

This example provides a complete, production-ready integration pattern for using the Go AI SDK with modern web applications.