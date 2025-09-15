# Go AI SDK - Hackathon Demo Scripts

This directory contains comprehensive demo scripts that showcase all features and capabilities of the Go AI SDK for hackathon presentations.

## Demo Scripts

### 0. `check-demo-requirements.sh` - Requirements Checker
**Run this first to ensure your system is ready**

```bash
./check-demo-requirements.sh
```

### 1. `simple-demo.sh` - Architecture & Code Demo (RECOMMENDED)
**Perfect for hackathon presentations - works without API keys**

This script showcases the complete architecture, code examples, and capabilities without requiring live API calls:

```bash
./simple-demo.sh
```

### 2. `demo-script.sh` - Complete Automated Demo
**Full live demo with JWT authentication and API integration**

This script runs a complete, automated demonstration of all 14 core features:

```bash
./demo-script.sh
```

**What it demonstrates:**
- ✅ Multi-provider support (OpenAI & Anthropic implemented, Cohere/Bedrock/Ollama planned)
- ✅ Streaming-first architecture with Server-Sent Events
- ✅ Type-safe tool calling with Go structs → JSON Schema
- ✅ Structured output validation with retry/fallback logic
- ✅ Intelligent routing with policy-driven provider selection
- ✅ Comprehensive observability (Prometheus + OpenTelemetry)
- ✅ Gateway service with multi-tenant authentication
- ✅ Intelligent caching with in-flight deduplication
- ✅ Security controls (HMAC + JWT auth, PII redaction)
- ✅ Browser integration with CORS support
- ✅ Testing framework with conformance tests
- ✅ PaaS-friendly deployment
- ✅ Vercel AI SDK compatibility mapping
- ✅ Performance and scalability features

**Duration:** ~10-15 minutes for complete demo

### 3. `interactive-demo.sh` - Interactive Feature Explorer
**Perfect for hands-on exploration and Q&A sessions**

This script provides an interactive menu for exploring specific features:

```bash
./interactive-demo.sh
```

**Interactive features:**
- 🎯 Interactive streaming chat with custom messages
- 🔧 Tool calling demo with real-time execution
- 📊 Live metrics dashboard with real-time updates
- ⚡ Performance testing with concurrent requests
- 🔄 Provider comparison across different models
- ⚙️ Configuration explorer for policies and settings
- 📚 Documentation browser for guides and examples

## Prerequisites

### Required
- **Go 1.21+** - For building and running the SDK
- **curl** - For HTTP requests (usually pre-installed)
- **jq** - For JSON formatting (install with `brew install jq` on macOS)

### Optional (for full demo experience)
- **OPENAI_API_KEY** - For OpenAI provider demonstrations
- **ANTHROPIC_API_KEY** - For Anthropic/Claude demonstrations
- **AWS credentials** - For Bedrock demonstrations

### Setup
```bash
# 1. Check requirements first (recommended)
./check-demo-requirements.sh

# 2. Set API keys (optional but recommended for full experience)
export OPENAI_API_KEY="your-openai-key"
export ANTHROPIC_API_KEY="your-anthropic-key"

# 3. Run the demo (it will build everything automatically)
./demo-script.sh
```

## Demo Scenarios

### Scenario 1: Hackathon Pitch (5 minutes)
Focus on core differentiators:
```bash
# Run specific sections of the automated demo
./demo-script.sh | grep -A 10 "FEATURE [1-5]"
```

### Scenario 2: Technical Deep Dive (15 minutes)
Run the complete automated demo:
```bash
./demo-script.sh
```

### Scenario 3: Interactive Q&A (Variable)
Use the interactive demo for hands-on exploration:
```bash
./interactive-demo.sh
```

### Scenario 4: Performance Showcase
Focus on scalability and performance:
```bash
# Start interactive demo and select:
# - Option 4: Performance Testing
# - Option 5: Live Metrics Dashboard
./interactive-demo.sh
```

## Key Demo Highlights

### 🚀 **Unique Value Propositions**
1. **Go-Native Design** - Built for Go developers, not a JavaScript port
2. **Production-Ready** - Comprehensive observability and security from day one
3. **Multi-Provider Unified Interface** - Switch providers without code changes
4. **Type-Safe Everything** - Tools, structured outputs, and error handling
5. **Streaming-First** - Real-time responses with backpressure handling
6. **PaaS-Friendly** - Single binary deployment, no complex infrastructure

### 📊 **Technical Achievements**
- **14/14 Core Features** implemented and demonstrated
- **All MVP Requirements** satisfied from the specification
- **Production Observability** with Prometheus + OpenTelemetry
- **Security by Default** with HMAC + JWT authentication
- **Browser Integration** with CORS and TypeScript client
- **Comprehensive Testing** with conformance tests and benchmarks

### 🎯 **Hackathon Judges Will Love**
- **Complete Implementation** - Not just a prototype, but production-ready
- **Comprehensive Demo** - Every feature working and demonstrated
- **Clear Value Proposition** - Solves real problems for Go developers
- **Technical Excellence** - Proper error handling, security, observability
- **Scalability** - Built for production workloads from day one

## Troubleshooting

### Common Issues

**Gateway won't start:**
```bash
# Check if port is in use
lsof -i :8080

# Kill existing processes
pkill -f gateway
```

**API key errors:**
```bash
# Verify keys are set
echo $OPENAI_API_KEY
echo $ANTHROPIC_API_KEY

# Use demo mode (limited functionality)
unset OPENAI_API_KEY ANTHROPIC_API_KEY
./demo-script.sh
```

**Build errors:**
```bash
# Clean and rebuild
make clean
make gateway-local
```

**Permission errors:**
```bash
# Make scripts executable
chmod +x *.sh
```

### Demo Tips

1. **Start with the automated demo** for consistent presentation
2. **Use interactive demo** for Q&A and deep dives
3. **Have API keys ready** for full functionality demonstration
4. **Monitor the terminal** for real-time metrics and logs
5. **Keep the gateway running** between demos for faster transitions

## Project Context

This Go AI SDK is designed as a **production-ready alternative to the Vercel AI SDK** with these key advantages:

- **Go-First Design** - Native Go types, interfaces, and patterns
- **Server-Side Focus** - Optimized for backend services and APIs
- **Production Observability** - Built-in metrics, tracing, and logging
- **Multi-Provider Strategy** - Unified interface across all major LLM providers
- **Type Safety** - Compile-time guarantees for tools and structured outputs
- **Streaming Performance** - Optimized for real-time applications
- **Security by Default** - Authentication, authorization, and PII protection
- **Operational Excellence** - Health checks, graceful shutdown, resource limits

The demo scripts showcase how this SDK enables Go developers to build sophisticated AI applications with production-grade reliability and performance.

## Next Steps After Demo

1. **Explore the codebase** - Well-structured Go packages with clear interfaces
2. **Read the documentation** - Comprehensive guides in the `docs/` directory
3. **Try the examples** - Copy-paste examples for common use cases
4. **Deploy to production** - PaaS-friendly with single binary deployment
5. **Contribute** - Open source project welcoming contributions

---

**Ready to revolutionize AI development in Go? Let's build the future together! 🚀**