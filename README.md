# Go AI SDK

🚀 **Production-ready Go alternative to Vercel AI SDK** with enterprise-grade features, intelligent routing, and comprehensive observability.

---

## ⚡ **TL;DR - Try It Now!**

```bash
git clone https://github.com/your-username/go-aisdk && cd go-aisdk && ./demo-script.sh
```

**That's it!** The demo runs in 2-3 minutes and shows all 14 enterprise features with real examples.

---

## 🎯 Quick Start - Try the Demo!

**Want to see it in action?** Run our comprehensive demo that showcases all 14 features:

```bash
# 1. Clone the repository
git clone https://github.com/your-username/go-aisdk
cd go-aisdk

# 2. Set up your API keys (optional - demo works without them)
cp .env.example .env
# Edit .env with your OpenAI/Anthropic API keys for full experience

# 3. Run the comprehensive demo (2-3 minutes)
./demo-script.sh
```

**That's it!** The demo will:
- ✅ Check prerequisites and build everything automatically
- ✅ Start a production gateway with real AI providers
- ✅ Demonstrate all 14 enterprise features with live examples
- ✅ Show real API calls, streaming, routing, and observability
- ✅ Clean up automatically when done

> **Note:** Demo works even without API keys (shows policy violations but demonstrates the architecture)

## 🎪 What the Demo Shows

The demo script showcases **14 comprehensive features** organized in categories:

### 🏗️ **Core Architecture (Features 1-2)**
- **Unified Provider Interface** - Works with OpenAI, Anthropic, and more
- **Production Gateway** - HTTP service with health checks and graceful shutdown

### 🚀 **AI Capabilities (Features 3-5)**
- **Streaming-First Architecture** - Real-time token streaming with Server-Sent Events
- **Type-Safe Tool Calling** - Go structs automatically converted to JSON Schema
- **Structured Output Validation** - Schema validation with automatic retry logic

### 🎯 **Intelligent Operations (Features 6-8)**
- **Intelligent Routing & Fallbacks** - Policy-driven provider selection with cost/latency budgets
- **Comprehensive Observability** - Prometheus metrics, OpenTelemetry tracing, real-time cost tracking
- **Intelligent Caching** - Deterministic caching with in-flight deduplication

### 🔒 **Security & Integration (Features 9-11)**
- **Enterprise Security** - Dual authentication (HMAC + JWT), PII redaction, idempotency keys
- **Browser Integration** - CORS support with TypeScript client examples
- **Testing Framework** - Conformance tests, evaluation harness, performance benchmarks

### 🌐 **Deployment & Compatibility (Features 12-14)**
- **PaaS-Friendly Deployment** - Single binary with embedded defaults for Heroku, Railway, Fly.io
- **Vercel AI SDK Compatibility** - Migration guide and feature mapping
- **Performance & Scalability** - Concurrent request handling with resource limits

## 🛠️ Prerequisites

The demo automatically checks and guides you through setup:

- **Go 1.21+** (required)
- **curl** (required) 
- **jq** (optional - for pretty JSON output)
- **API Keys** (optional - demo works without them but shows policy violations)

## 🔑 API Keys Setup (Optional)

For the full experience with real AI responses:

```bash
# Copy the example environment file
cp .env.example .env

# Edit .env and add your keys:
export OPENAI_API_KEY="sk-your-openai-key-here"
export ANTHROPIC_API_KEY="sk-ant-your-anthropic-key-here"
```

**Don't have API keys?** No problem! The demo still works and shows:
- ✅ Complete architecture and infrastructure
- ✅ All enterprise features and capabilities  
- ✅ Policy violations (which demonstrates the routing system)
- ✅ Health checks, metrics, and observability

## 🚀 Manual Usage (After Demo)

If you want to use the gateway manually after running the demo:

```bash
# Build the gateway
go build -o bin/gateway cmd/gateway/main.go

# Start the gateway
source .env  # Load your API keys
./bin/gateway --config configs/defaults.yaml

# In another terminal, generate a JWT token
go build -o bin/generate-demo-jwt generate-demo-jwt.go
JWT_TOKEN=$(./bin/generate-demo-jwt "your-jwt-secret-32-chars-minimum")

# Make API calls
curl -X POST http://localhost:8080/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $JWT_TOKEN" \
  -d '{
    "messages": [{"role": "user", "content": [{"type": "text", "data": "Hello!"}]}],
    "model": "openai:gpt-4o-mini",
    "max_tokens": 100
  }'
```

## 📊 Health Checks & Monitoring

```bash
# Health endpoints (no auth required)
curl http://localhost:8080/live    # Liveness check
curl http://localhost:8080/ready   # Readiness check
curl http://localhost:8080/metrics # Prometheus metrics
```

## 🏗️ Project Structure

```
.
├── demo-script.sh           # 🎪 Comprehensive demo (START HERE!)
├── cmd/gateway/             # Gateway service entry point
├── internal/
│   ├── types/              # Core data types and error model
│   ├── provider/           # Provider implementations (OpenAI, Anthropic)
│   ├── router/             # Intelligent routing and fallback logic
│   ├── gateway/            # HTTP gateway server
│   ├── auth/               # HMAC + JWT authentication
│   ├── streaming/          # Server-Sent Events streaming
│   └── middleware/         # HTTP middleware (CORS, logging, etc.)
├── configs/                # Configuration files and examples
├── deploy/                 # Deployment guides (Heroku, Railway, Fly.io)
├── docs/                   # Documentation and migration guides
├── bin/                    # Built binaries (created by demo/build)
└── .env.example           # Environment variable template
```

## 🎯 Why Go AI SDK?

**Compared to Vercel AI SDK:**

| Feature | Vercel AI SDK | Go AI SDK |
|---------|---------------|-----------|
| **Target** | React/Next.js frontend | Go backend services |
| **Streaming** | React hooks | Server-Sent Events |
| **Providers** | 20+ providers | 5 core providers (production-focused) |
| **Tool Calling** | JavaScript functions | Go structs with JSON Schema |
| **Authentication** | API keys in frontend | HMAC (server) + JWT (browser) |
| **Observability** | Basic logging | Prometheus + OpenTelemetry + cost tracking |
| **Caching** | Client-side React state | Server-side deterministic caching |
| **Deployment** | Vercel-optimized | PaaS-friendly (Heroku, Railway, Fly.io) |

**Perfect for:**
- 🏢 **Enterprise backends** requiring observability and security
- 🔄 **Multi-provider setups** with intelligent routing and fallbacks  
- 📊 **Cost-conscious applications** with real-time usage tracking
- 🚀 **Production services** needing reliability and performance
- 🔒 **Secure environments** with proper authentication and PII handling

## 📚 Documentation & Examples

- **[Compatibility Guide](docs/COMPATIBILITY.md)** - Mapping from Vercel AI SDK to Go AI SDK
- **[Migration Examples](docs/MIGRATION_EXAMPLES.md)** - Practical migration patterns  
- **[CORS Configuration](configs/cors-examples.yaml)** - Browser integration examples
- **[Deployment Guides](deploy/)** - Heroku, Railway, Fly.io, DigitalOcean setup

## 🌐 Deployment Options

**Single Binary Deployment:**
```bash
# The demo builds everything, but for production:
go build -o gateway cmd/gateway/main.go
./gateway  # Runs with embedded defaults
```

**PaaS Platforms:**
- **Heroku**: `git push heroku main` (uses Procfile)
- **Railway**: Connect GitHub repo (auto-deploys)
- **Fly.io**: `fly deploy` (uses Dockerfile)
- **DigitalOcean**: App Platform deployment

See [deployment guides](deploy/) for platform-specific instructions.

## 🤝 Contributing & Development

```bash
# Run tests
go test ./...

# Format code  
go fmt ./...

# Build for development
go build -o bin/gateway cmd/gateway/main.go

# Run with hot reload (requires air)
air
```

## 📄 License

MIT License - see [LICENSE](LICENSE) for details.

## 🎉 Ready to Try It?

**Just run the demo!**

```bash
git clone https://github.com/your-username/go-aisdk
cd go-aisdk
./demo-script.sh
```

The demo is self-contained and will guide you through everything. Perfect for:
- 🎯 **Hackathon presentations** (2-3 minute comprehensive demo)
- 🏢 **Enterprise evaluations** (shows production-ready features)
- 🚀 **Quick prototyping** (get started immediately)
- 📚 **Learning Go AI patterns** (see real implementation examples)

---

## 🔧 Troubleshooting

**Demo fails with "Go not found"?**
```bash
# Install Go 1.21+ from https://golang.org/doc/install
go version  # Should show 1.21 or higher
```

**Demo fails with "curl not found"?**
```bash
# macOS: brew install curl
# Ubuntu/Debian: apt-get install curl
# Windows: Use WSL or install curl for Windows
```

**Want prettier JSON output?**
```bash
# macOS: brew install jq
# Ubuntu/Debian: apt-get install jq
# Optional but recommended for better demo experience
```

**API calls failing?**
- Demo works without API keys (shows architecture)
- For real AI responses, add keys to `.env` file
- Check that keys start with `sk-` (OpenAI) or `sk-ant-` (Anthropic)

**Port 8080 already in use?**
```bash
# Kill any existing processes on port 8080
lsof -ti:8080 | xargs kill -9
```

---

**Questions?** The demo script includes detailed explanations of each feature and shows real working examples. Start there!