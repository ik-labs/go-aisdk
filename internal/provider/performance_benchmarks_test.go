package provider

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// BenchmarkProviderChat benchmarks basic chat functionality
func BenchmarkProviderChat(b *testing.B) {
	provider := NewTestMockProvider("benchmark-provider", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello, world!"},
				},
			},
		},
		Model: "test-model",
		Metadata: types.RequestMetadata{
			RequestID: "benchmark",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, err := provider.Chat(ctx, request)
			if err != nil {
				b.Fatalf("Chat request failed: %v", err)
			}
		}
	})
}

// BenchmarkProviderStream benchmarks streaming functionality
func BenchmarkProviderStream(b *testing.B) {
	provider := NewTestMockProvider("benchmark-provider", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count to 10"},
				},
			},
		},
		Model: "test-model",
		Metadata: types.RequestMetadata{
			RequestID: "benchmark-stream",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			stream, err := provider.Stream(ctx, request)
			if err != nil {
				b.Fatalf("Stream request failed: %v", err)
			}

			// Consume all events
			for event := range stream.Events() {
				if event.Type == types.EventTypeDone || event.Type == types.EventTypeError {
					break
				}
			}

			stream.Close()
		}
	})
}

// BenchmarkConformanceRunner benchmarks the conformance runner
func BenchmarkConformanceRunner(b *testing.B) {
	runner := NewConformanceRunner(30 * time.Second)
	provider := NewTestMockProvider("benchmark-provider", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	test := ConformanceTest{
		Name:        "benchmark_test",
		Description: "Benchmark test",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Hello"},
					},
				},
			},
			Model: "test-model",
			Metadata: types.RequestMetadata{
				RequestID: "benchmark",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 1, Max: 100},
			ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.01},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       100.0,
			LatencyPercent:    100.0,
			MaxLatency:        10 * time.Second,
		},
		Timeout: 30 * time.Second,
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result := runner.RunTest(ctx, provider, test)
		if !result.Passed {
			b.Fatalf("Test failed: %v", result.Error)
		}
	}
}

// BenchmarkMemoryUsage benchmarks memory usage patterns
func BenchmarkMemoryUsage(b *testing.B) {
	provider := NewTestMockProvider("memory-benchmark", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	// Large request to test memory usage
	largeContent := generateTestContent(10000) // ~10KB content
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: largeContent},
				},
			},
		},
		Model:     "test-model",
		MaxTokens: 2000,
		Metadata: types.RequestMetadata{
			RequestID: "memory-benchmark",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := provider.Chat(ctx, request)
		if err != nil {
			b.Fatalf("Chat request failed: %v", err)
		}
	}
}

// BenchmarkConcurrentRequests benchmarks concurrent request handling
func BenchmarkConcurrentRequests(b *testing.B) {
	provider := NewTestMockProvider("concurrent-benchmark", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello, concurrent world!"},
				},
			},
		},
		Model: "test-model",
		Metadata: types.RequestMetadata{
			RequestID: "concurrent-benchmark",
		},
	}

	ctx := context.Background()

	// Test different concurrency levels
	concurrencyLevels := []int{1, 5, 10, 20, 50}

	for _, concurrency := range concurrencyLevels {
		b.Run(fmt.Sprintf("Concurrency_%d", concurrency), func(b *testing.B) {
			b.SetParallelism(concurrency)
			b.ResetTimer()

			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					req := request
					req.Metadata.RequestID = fmt.Sprintf("concurrent-%d", time.Now().UnixNano())

					_, err := provider.Chat(ctx, req)
					if err != nil {
						b.Fatalf("Concurrent request failed: %v", err)
					}
				}
			})
		})
	}
}
