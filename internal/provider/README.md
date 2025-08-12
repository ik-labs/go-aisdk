# Provider Adapter Framework

This package provides the foundation for implementing AI provider adapters with comprehensive testing and conformance validation.

## Overview

The Provider Adapter Framework consists of:

1. **Provider Interface**: Common interface that all providers must implement
2. **Capabilities System**: Structured way to describe provider capabilities
3. **Registry**: Central registration and discovery system for providers
4. **Conformance Testing**: Comprehensive test suite that all providers must pass
5. **Base Test Suite**: Standard tests for provider interface compliance

## Core Components

### Provider Interface

All provider adapters must implement the `Provider` interface:

```go
type Provider interface {
    Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error)
    Stream(ctx context.Context, req types.ChatRequest) (Stream, error)
    Capabilities() Capabilities
    Cost(usage types.TokenUsage) types.CostEstimate
    Name() string
    Models() []string
}
```

### Capabilities

The `Capabilities` struct describes what features a provider supports:

```go
type Capabilities struct {
    Tools             bool   `json:"tools"`              // Supports tool calling
    JSONMode          bool   `json:"json_mode"`          // Supports JSON mode
    Vision            bool   `json:"vision"`             // Supports image inputs
    ParallelToolCalls bool   `json:"parallel_tool_calls"` // Supports parallel tool execution
    MaxTokens         int    `json:"max_tokens"`         // Maximum tokens supported
    StreamGranularity string `json:"stream_granularity"` // "token", "word", or "sentence"
}
```

### Registry

The registry provides capability-based provider discovery:

```go
registry := NewRegistry()

// Register a provider
err := registry.Register("openai", openaiProvider)

// Find providers by capability
toolsProviders := registry.GetByCapability(Capabilities{Tools: true})

// Find providers by model
gpt4Providers := registry.GetByModel("gpt-4")

// Get all provider information
allProviders := registry.ListAll()
```

## Testing Framework

### Base Adapter Tests

Every provider adapter should run the base test suite:

```go
func TestMyAdapter(t *testing.T) {
    adapter := NewMyAdapter()
    
    suite := &BaseAdapterTestSuite{
        Provider: adapter,
        TestName: "MyAdapter",
    }
    
    suite.RunBaseAdapterTests(t)
}
```

The base test suite validates:
- Interface implementation
- Capability reporting consistency
- Model listing
- Basic chat functionality
- Streaming functionality
- Error handling
- Timeout behavior
- Cost calculation

### Conformance Testing

Conformance tests validate provider behavior against golden standards:

```go
func TestMyAdapterConformance(t *testing.T) {
    adapter := NewMyAdapter()
    runner := NewConformanceRunner(30 * time.Second)
    suite := CreateConformanceTestSuite()
    
    for _, test := range suite.Tests {
        result := runner.RunTest(context.Background(), adapter, test)
        assert.True(t, result.Passed, "Test %s should pass", test.Name)
    }
}
```

### Custom Conformance Tests

You can create custom conformance tests for specific scenarios:

```go
customTest := ConformanceTest{
    Name:        "tool_calling_test",
    Description: "Test tool calling functionality",
    Request: types.ChatRequest{
        Messages: []types.Message{
            {
                Role: types.RoleUser,
                Content: []types.Content{
                    {Type: types.ContentTypeText, Data: "What's the weather like?"},
                },
            },
        },
        Tools: []types.ToolDefinition{
            {
                Name:        "get_weather",
                Description: "Get current weather",
                Schema: map[string]interface{}{
                    "type": "object",
                    "properties": map[string]interface{}{
                        "location": map[string]interface{}{
                            "type": "string",
                            "description": "City name",
                        },
                    },
                    "required": []string{"location"},
                },
            },
        },
        Model:       "your-model",
        MaxTokens:   100,
        Temperature: 0.1,
        Stream:      false,
    },
    Golden: GoldenResponse{
        ExpectedTokens: TokenRange{Min: 10, Max: 100},
        ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.01},
        RequiredEvents: []types.EventType{types.EventTypeToolCall},
        ContentValidation: ContentValidator{
            MinLength: 10,
            MaxLength: 500,
        },
    },
    Tolerances: ValidationTolerance{
        TokenCountPercent: 20.0,
        CostPercent:       50.0,
        LatencyPercent:    100.0,
        MaxLatency:        10 * time.Second,
    },
    Timeout: 15 * time.Second,
    Tags:    []string{"tools", "weather"},
}
```

## Implementation Guidelines

### Error Handling

Always return properly typed errors:

```go
func (p *MyProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
    // Validate input
    if req.Model == "" {
        return nil, types.NewAPIError(types.ErrInvalidParams, "Model is required")
    }
    
    // Check for timeout
    select {
    case <-ctx.Done():
        return nil, types.NewAPIError(types.ErrTimeout, "Request timeout")
    default:
    }
    
    // Handle provider-specific errors
    resp, err := p.callProviderAPI(ctx, req)
    if err != nil {
        if isRateLimitError(err) {
            return nil, types.NewAPIError(types.ErrRateLimited, "Rate limit exceeded")
        }
        return nil, types.NewAPIError(types.ErrProviderUnavailable, "Provider error")
    }
    
    return resp, nil
}
```

### Streaming Implementation

Implement streaming with proper resource management:

```go
func (p *MyProvider) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
    events := make(chan types.StreamEvent, 100) // Buffered channel
    
    go func() {
        defer close(events)
        
        // Stream processing logic
        for token := range p.streamTokens(ctx, req) {
            select {
            case events <- types.StreamEvent{
                Type: types.EventTypeToken,
                Data: types.TokenEvent{
                    Delta:     token,
                    RequestID: req.Metadata.RequestID,
                    Seq:       seq,
                    Model:     req.Model,
                },
                RequestID: req.Metadata.RequestID,
                Timestamp: time.Now(),
            }:
            case <-ctx.Done():
                return
            }
        }
        
        // Send completion event
        events <- types.StreamEvent{
            Type: types.EventTypeDone,
            Data: types.DoneEvent{
                Usage: finalUsage,
                Cost:  finalCost,
            },
            RequestID: req.Metadata.RequestID,
            Timestamp: time.Now(),
        }
    }()
    
    return NewStream(events, nil), nil
}
```

### Cost Calculation

Implement accurate cost calculation:

```go
func (p *MyProvider) Cost(usage types.TokenUsage) types.CostEstimate {
    pricing := p.getPricing(usage.Model)
    
    promptCost := float64(usage.PromptTokens) * pricing.PromptPrice
    completionCost := float64(usage.CompletionTokens) * pricing.CompletionPrice
    
    return types.CostEstimate{
        PromptCost:     promptCost,
        CompletionCost: completionCost,
        TotalCost:      promptCost + completionCost,
        Currency:       "USD",
        Estimated:      usage.PromptTokens == 0, // Estimated if no actual usage
        PricingVersion: pricing.Version,
    }
}
```

## Requirements Mapping

This implementation satisfies the following requirements:

- **1.3**: Conformance test suite with golden prompts and error mapping validation
- **1.4**: Adapter registration system with capability discovery  
- **17.1**: Base adapter tests that all providers must pass
- **17.3**: Capability discovery and provider selection

## Testing Your Implementation

1. **Run Base Tests**: Ensure your provider passes all base adapter tests
2. **Run Conformance Tests**: Validate against the standard conformance suite
3. **Add Custom Tests**: Create provider-specific conformance tests
4. **Integration Tests**: Test with the registry and capability discovery
5. **Performance Tests**: Validate latency and throughput requirements

## Example Usage

See `adapter_example_test.go` for a complete example of implementing and testing a provider adapter using this framework.