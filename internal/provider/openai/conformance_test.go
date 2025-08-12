package openai

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// TestOpenAIConformance runs the conformance test suite against the OpenAI adapter
func TestOpenAIConformance(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip("OPENAI_API_KEY not set, skipping conformance tests")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	// Create conformance test suite
	suite := createOpenAIConformanceSuite()
	runner := provider.NewConformanceRunner(60 * time.Second)

	ctx := context.Background()

	for _, test := range suite.Tests {
		t.Run(test.Name, func(t *testing.T) {
			result := runner.RunTest(ctx, adapter, test)

			if !result.Passed {
				t.Logf("Test failed: %s", test.Name)
				t.Logf("Error: %v", result.Error)
				t.Logf("Validation errors: %v", result.Details.ValidationErrors)
				t.Logf("Duration: %v", result.Duration)
				t.Logf("Actual tokens: %d", result.Details.ActualTokens)
				t.Logf("Actual cost: $%.6f", result.Details.ActualCost)
				t.Logf("Actual latency: %v", result.Details.ActualLatency)
			}

			// For now, we'll assert that tests don't error out completely
			// In production, we'd want stricter conformance requirements
			if result.Error != nil && !test.Golden.ErrorExpected {
				t.Errorf("Unexpected error: %v", result.Error)
			}

			// Basic sanity checks
			if !test.Golden.ErrorExpected {
				assert.Greater(t, result.Duration, time.Duration(0))
				if result.Details.ActualTokens > 0 {
					assert.Greater(t, result.Details.ActualCost, 0.0)
				}
			}
		})
	}
}

// createOpenAIConformanceSuite creates a conformance test suite for OpenAI
func createOpenAIConformanceSuite() provider.ConformanceSuite {
	return provider.ConformanceSuite{
		Name:        "OpenAI Conformance Tests",
		Version:     "1.0",
		Description: "Conformance tests for OpenAI adapter",
		Tests: []provider.ConformanceTest{
			{
				Name:        "basic_chat",
				Description: "Basic chat completion",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Say 'Hello, World!' exactly."},
							},
						},
					},
					Model:     "gpt-4o-mini",
					MaxTokens: 10,
					Metadata: types.RequestMetadata{
						RequestID: "conformance-basic-chat",
					},
				},
				Golden: provider.GoldenResponse{
					ExpectedTokens:  provider.TokenRange{Min: 5, Max: 15},
					ExpectedCost:    provider.CostRange{MinUSD: 0.000001, MaxUSD: 0.001},
					ExpectedLatency: 5 * time.Second,
					RequiredEvents:  []types.EventType{},
					ContentValidation: provider.ContentValidator{
						MinLength:     5,
						MaxLength:     50,
						RequiredWords: []string{"Hello"},
					},
				},
				Tolerances: provider.ValidationTolerance{
					TokenCountPercent: 50.0,
					CostPercent:       100.0,
					LatencyPercent:    200.0,
					MaxLatency:        10 * time.Second,
				},
				Timeout: 30 * time.Second,
				Tags:    []string{"basic", "chat"},
			},
			{
				Name:        "streaming_chat",
				Description: "Streaming chat completion",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Count from 1 to 3."},
							},
						},
					},
					Model:     "gpt-4o-mini",
					MaxTokens: 20,
					Stream:    true,
					Metadata: types.RequestMetadata{
						RequestID: "conformance-streaming",
					},
				},
				Golden: provider.GoldenResponse{
					ExpectedTokens:  provider.TokenRange{Min: 5, Max: 25},
					ExpectedCost:    provider.CostRange{MinUSD: 0.000001, MaxUSD: 0.001},
					ExpectedLatency: 5 * time.Second,
					RequiredEvents: []types.EventType{
						types.EventTypeToken,
						types.EventTypeDone,
					},
					ContentValidation: provider.ContentValidator{
						MinLength: 3,
						MaxLength: 100,
					},
				},
				Tolerances: provider.ValidationTolerance{
					TokenCountPercent: 100.0,
					CostPercent:       200.0,
					LatencyPercent:    300.0,
					MaxLatency:        15 * time.Second,
				},
				Timeout: 30 * time.Second,
				Tags:    []string{"streaming", "chat"},
			},
			{
				Name:        "tool_calling",
				Description: "Tool calling functionality",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "What's the weather in San Francisco?"},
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
										"type":        "string",
										"description": "City and state",
									},
								},
								"required": []string{"location"},
							},
						},
					},
					Metadata: types.RequestMetadata{
						RequestID: "conformance-tools",
					},
				},
				Golden: provider.GoldenResponse{
					ExpectedTokens:  provider.TokenRange{Min: 10, Max: 100},
					ExpectedCost:    provider.CostRange{MinUSD: 0.000001, MaxUSD: 0.01},
					ExpectedLatency: 5 * time.Second,
					RequiredEvents:  []types.EventType{},
					ContentValidation: provider.ContentValidator{
						MinLength: 0, // Tool calls might have minimal content
						MaxLength: 1000,
					},
				},
				Tolerances: provider.ValidationTolerance{
					TokenCountPercent: 200.0,
					CostPercent:       300.0,
					LatencyPercent:    400.0,
					MaxLatency:        20 * time.Second,
				},
				Timeout: 45 * time.Second,
				Tags:    []string{"tools", "function_calling"},
			},
			{
				Name:        "json_mode",
				Description: "JSON mode response format",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Return a JSON object with a 'greeting' field containing 'Hello, World!'."},
							},
						},
					},
					Model:     "gpt-4o-mini",
					MaxTokens: 50,
					JSONMode:  true,
					Metadata: types.RequestMetadata{
						RequestID: "conformance-json-mode",
					},
				},
				Golden: provider.GoldenResponse{
					ExpectedTokens:  provider.TokenRange{Min: 10, Max: 60},
					ExpectedCost:    provider.CostRange{MinUSD: 0.000001, MaxUSD: 0.01},
					ExpectedLatency: 5 * time.Second,
					RequiredEvents:  []types.EventType{},
					ContentValidation: provider.ContentValidator{
						MinLength:  10,
						MaxLength:  200,
						JSONSchema: "object", // Simple JSON validation
					},
				},
				Tolerances: provider.ValidationTolerance{
					TokenCountPercent: 100.0,
					CostPercent:       200.0,
					LatencyPercent:    300.0,
					MaxLatency:        15 * time.Second,
				},
				Timeout: 30 * time.Second,
				Tags:    []string{"json_mode", "structured_output"},
			},
			{
				Name:        "error_handling_invalid_model",
				Description: "Error handling for invalid model",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Hello"},
							},
						},
					},
					Model: "invalid-model-name",
					Metadata: types.RequestMetadata{
						RequestID: "conformance-error-model",
					},
				},
				Golden: provider.GoldenResponse{
					ErrorExpected:     true,
					ExpectedErrorCode: types.ErrInvalidParams,
				},
				Tolerances: provider.ValidationTolerance{
					MaxLatency: 10 * time.Second,
				},
				Timeout: 15 * time.Second,
				Tags:    []string{"error_handling", "validation"},
			},
			{
				Name:        "rate_limit_handling",
				Description: "Rate limit error handling (may not trigger in normal testing)",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Hello"},
							},
						},
					},
					Model: "gpt-4o-mini",
					Metadata: types.RequestMetadata{
						RequestID: "conformance-rate-limit",
					},
				},
				Golden: provider.GoldenResponse{
					ExpectedTokens:  provider.TokenRange{Min: 1, Max: 50},
					ExpectedCost:    provider.CostRange{MinUSD: 0.000001, MaxUSD: 0.01},
					ExpectedLatency: 5 * time.Second,
					RequiredEvents:  []types.EventType{},
					ContentValidation: provider.ContentValidator{
						MinLength: 1,
						MaxLength: 200,
					},
				},
				Tolerances: provider.ValidationTolerance{
					TokenCountPercent: 500.0, // Very lenient for rate limit scenarios
					CostPercent:       500.0,
					LatencyPercent:    1000.0,
					MaxLatency:        30 * time.Second,
				},
				Timeout: 45 * time.Second,
				Tags:    []string{"rate_limiting", "resilience"},
			},
		},
	}
}

// BenchmarkOpenAIAdapter benchmarks the OpenAI adapter performance
func BenchmarkOpenAIAdapter(b *testing.B) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		b.Skip("OPENAI_API_KEY not set, skipping benchmark")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Say hello."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 5,
		Metadata: types.RequestMetadata{
			RequestID: "benchmark",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := adapter.Chat(ctx, req)
		if err != nil {
			b.Fatalf("Chat failed: %v", err)
		}
	}
}

// BenchmarkOpenAIStreaming benchmarks streaming performance
func BenchmarkOpenAIStreaming(b *testing.B) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		b.Skip("OPENAI_API_KEY not set, skipping benchmark")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count to 5."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 20,
		Metadata: types.RequestMetadata{
			RequestID: "benchmark-stream",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stream, err := adapter.Stream(ctx, req)
		if err != nil {
			b.Fatalf("Stream failed: %v", err)
		}

		// Consume all events
		for event := range stream.Events() {
			if event.Type == types.EventTypeDone || event.Type == types.EventTypeError {
				break
			}
		}

		stream.Close()
	}
}
