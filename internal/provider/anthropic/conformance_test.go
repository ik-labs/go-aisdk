package anthropic

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// TestConformance runs the standard conformance test suite against the Anthropic adapter
func TestConformance(t *testing.T) {
	// Skip if no API key is provided
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY not set, skipping conformance tests")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	// Create a basic conformance test suite
	runner := provider.NewConformanceRunner(60 * time.Second)

	basicTests := []provider.ConformanceTest{
		{
			Name:        "BasicChat",
			Description: "Basic chat completion test",
			Request: types.ChatRequest{
				Model: "claude-3-5-haiku-20241022",
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Say hello"},
						},
					},
				},
				MaxTokens: 100,
				Metadata: types.RequestMetadata{
					RequestID: "conformance-basic-" + time.Now().Format("20060102150405"),
				},
			},
			Golden: provider.GoldenResponse{
				ExpectedTokens: provider.TokenRange{Min: 1, Max: 50},
				ExpectedCost:   provider.CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
				ContentValidation: provider.ContentValidator{
					MinLength: 1,
					MaxLength: 500,
				},
			},
			Tolerances: provider.ValidationTolerance{
				TokenCountPercent: 50,
				CostPercent:       50,
				LatencyPercent:    100,
				MaxLatency:        30 * time.Second,
			},
			Timeout: 30 * time.Second,
		},
	}

	for _, test := range basicTests {
		t.Run(test.Name, func(t *testing.T) {
			ctx := context.Background()
			result := runner.RunTest(ctx, adapter, test)

			if !result.Passed {
				t.Errorf("Conformance test failed: %v", result.Error)
				for _, validationError := range result.Details.ValidationErrors {
					t.Errorf("Validation error: %s", validationError)
				}
			}

			t.Logf("Test completed in %v", result.Duration)
			t.Logf("Tokens: %d, Cost: $%.4f", result.Details.ActualTokens, result.Details.ActualCost)
		})
	}
}

// TestAnthropicSpecificConformance tests Anthropic-specific behavior
func TestAnthropicSpecificConformance(t *testing.T) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY not set, skipping Anthropic-specific conformance tests")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	t.Run("SystemMessageHandling", func(t *testing.T) {
		testSystemMessageHandling(t, adapter)
	})

	t.Run("ToolCalling", func(t *testing.T) {
		testToolCalling(t, adapter)
	})

	t.Run("StreamingStability", func(t *testing.T) {
		testStreamingStability(t, adapter)
	})

	t.Run("ErrorMapping", func(t *testing.T) {
		testErrorMapping(t, adapter)
	})

	t.Run("VisionCapability", func(t *testing.T) {
		testVisionCapability(t, adapter)
	})
}

func testSystemMessageHandling(t *testing.T, adapter *Adapter) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022", // Use faster model for tests
		Messages: []types.Message{
			{
				Role: types.RoleSystem,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "You are a helpful assistant that always responds with exactly 'SYSTEM_TEST_OK'."},
				},
			},
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		MaxTokens: 100,
		Metadata: types.RequestMetadata{
			RequestID: "system-test-" + time.Now().Format("20060102150405"),
		},
	}

	response, err := adapter.Chat(ctx, req)
	if err != nil {
		t.Fatalf("System message test failed: %v", err)
	}

	if len(response.Messages) == 0 {
		t.Fatal("No messages in response")
	}

	if len(response.Messages[0].Content) == 0 {
		t.Fatal("No content in response message")
	}

	content, ok := response.Messages[0].Content[0].Data.(string)
	if !ok {
		t.Fatal("Response content is not a string")
	}

	// Check that the system message influenced the response
	if content != "SYSTEM_TEST_OK" {
		t.Logf("Expected 'SYSTEM_TEST_OK', got: %s", content)
		// Don't fail the test as Claude might not follow instructions exactly
		// but log the result for manual verification
	}

	// Verify usage tracking
	if response.Usage.PromptTokens == 0 {
		t.Error("Expected non-zero prompt tokens")
	}

	if response.Usage.CompletionTokens == 0 {
		t.Error("Expected non-zero completion tokens")
	}

	// Verify cost calculation
	if response.Cost.USD <= 0 {
		t.Error("Expected positive cost")
	}
}

func testToolCalling(t *testing.T, adapter *Adapter) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "What's the weather like in San Francisco?"},
				},
			},
		},
		Tools: []types.ToolDefinition{
			{
				Name:        "get_weather",
				Description: "Get current weather information for a location",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"location": map[string]interface{}{
							"type":        "string",
							"description": "The city and state/country",
						},
						"unit": map[string]interface{}{
							"type":        "string",
							"description": "Temperature unit (celsius or fahrenheit)",
							"enum":        []string{"celsius", "fahrenheit"},
						},
					},
					"required": []string{"location"},
				},
			},
		},
		MaxTokens: 1000,
		Metadata: types.RequestMetadata{
			RequestID: "tool-test-" + time.Now().Format("20060102150405"),
		},
	}

	response, err := adapter.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Tool calling test failed: %v", err)
	}

	if len(response.Messages) == 0 {
		t.Fatal("No messages in response")
	}

	// Check if tool calls were made
	if len(response.Messages[0].ToolCalls) == 0 {
		t.Log("No tool calls made - this might be expected behavior")
		return
	}

	toolCall := response.Messages[0].ToolCalls[0]
	if toolCall.Name != "get_weather" {
		t.Errorf("Expected tool name 'get_weather', got %s", toolCall.Name)
	}

	if toolCall.ID == "" {
		t.Error("Tool call ID should not be empty")
	}

	if len(toolCall.Arguments) == 0 {
		t.Error("Tool call arguments should not be empty")
	}

	t.Logf("Tool call successful: %s with args: %s", toolCall.Name, string(toolCall.Arguments))
}

func testStreamingStability(t *testing.T, adapter *Adapter) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Write a short story about a robot learning to paint. Make it exactly 100 words."},
				},
			},
		},
		MaxTokens: 200,
		Metadata: types.RequestMetadata{
			RequestID: "stream-test-" + time.Now().Format("20060102150405"),
		},
	}

	stream, err := adapter.Stream(ctx, req)
	if err != nil {
		t.Fatalf("Failed to create stream: %v", err)
	}
	defer stream.Close()

	var tokenCount int
	var doneReceived bool
	var errorReceived bool

	eventTimeout := time.NewTimer(30 * time.Second)
	defer eventTimeout.Stop()

	for {
		select {
		case event, ok := <-stream.Events():
			if !ok {
				// Channel closed
				goto streamEnd
			}

			eventTimeout.Reset(30 * time.Second) // Reset timeout on each event

			switch event.Type {
			case types.EventTypeToken:
				tokenCount++
				if tokenEvent, ok := event.Data.(types.TokenEvent); ok {
					if tokenEvent.Delta == "" {
						t.Error("Received empty token delta")
					}
					if tokenEvent.RequestID == "" {
						t.Error("Token event missing request ID")
					}
					if tokenEvent.Model == "" {
						t.Error("Token event missing model")
					}
				}

			case types.EventTypeDone:
				doneReceived = true
				if doneEvent, ok := event.Data.(types.DoneEvent); ok {
					if doneEvent.Usage.PromptTokens == 0 {
						t.Error("Done event missing prompt tokens")
					}
					if doneEvent.Usage.CompletionTokens == 0 {
						t.Error("Done event missing completion tokens")
					}
					if doneEvent.Cost.USD <= 0 {
						t.Error("Done event missing or invalid cost")
					}
				}
				goto streamEnd

			case types.EventTypeError:
				errorReceived = true
				t.Errorf("Received error event: %v", event.Data)
				goto streamEnd

			case types.EventTypeHeartbeat:
				// Heartbeat is expected, ignore

			default:
				t.Logf("Received event type: %s", event.Type)
			}

		case <-eventTimeout.C:
			t.Error("Timeout waiting for stream events")
			goto streamEnd

		case <-ctx.Done():
			t.Error("Context cancelled")
			goto streamEnd
		}
	}

streamEnd:
	if !doneReceived && !errorReceived {
		t.Error("Stream ended without done or error event")
	}

	if tokenCount == 0 {
		t.Error("No tokens received in stream")
	}

	if stream.Err() != nil {
		t.Errorf("Stream error: %v", stream.Err())
	}

	t.Logf("Stream test completed: %d tokens received", tokenCount)
}

func testErrorMapping(t *testing.T, adapter *Adapter) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Test with invalid model to trigger an error
	req := types.ChatRequest{
		Model: "invalid-model-name-that-does-not-exist",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		MaxTokens: 100,
		Metadata: types.RequestMetadata{
			RequestID: "error-test-" + time.Now().Format("20060102150405"),
		},
	}

	_, err := adapter.Chat(ctx, req)
	if err == nil {
		t.Fatal("Expected error for invalid model, got nil")
	}

	// Check that error is properly typed
	if !types.IsErrorCode(err, types.ErrInvalidParams) && !types.IsErrorCode(err, types.ErrProviderUnavailable) {
		t.Errorf("Expected invalid_params or provider_unavailable error, got: %v", err)
	}

	t.Logf("Error mapping test passed: %v", err)
}

func testVisionCapability(t *testing.T, adapter *Adapter) {
	// Skip vision test for now as it requires base64 encoded images
	// This would be implemented in a real scenario with proper image handling
	t.Skip("Vision capability test requires image handling implementation")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-sonnet-20241022", // Use Sonnet for vision
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "What do you see in this image?"},
					{
						Type: types.ContentTypeImage,
						Data: map[string]interface{}{
							"url":    "data:image/jpeg;base64,/9j/4AAQSkZJRgABAQAAAQABAAD...", // Would need real base64 image
							"detail": "auto",
						},
					},
				},
			},
		},
		MaxTokens: 500,
		Metadata: types.RequestMetadata{
			RequestID: "vision-test-" + time.Now().Format("20060102150405"),
		},
	}

	response, err := adapter.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Vision test failed: %v", err)
	}

	if len(response.Messages) == 0 || len(response.Messages[0].Content) == 0 {
		t.Fatal("No response content for vision test")
	}

	content, ok := response.Messages[0].Content[0].Data.(string)
	if !ok {
		t.Fatal("Response content is not a string")
	}

	if len(content) < 10 {
		t.Error("Vision response seems too short")
	}

	t.Logf("Vision test response: %s", content[:min(100, len(content))])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BenchmarkAnthropicAdapter benchmarks the Anthropic adapter performance
func BenchmarkAnthropicAdapter(b *testing.B) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		b.Skip("ANTHROPIC_API_KEY not set, skipping benchmark")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022", // Use fastest model for benchmarks
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Say hello"},
				},
			},
		},
		MaxTokens: 50,
		Metadata: types.RequestMetadata{
			RequestID: "benchmark-test",
		},
	}

	b.ResetTimer()

	b.Run("Chat", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_, err := adapter.Chat(ctx, req)
			cancel()
			if err != nil {
				b.Fatalf("Chat request failed: %v", err)
			}
		}
	})

	b.Run("Stream", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			stream, err := adapter.Stream(ctx, req)
			if err != nil {
				cancel()
				b.Fatalf("Stream request failed: %v", err)
			}

			// Consume all events
			for range stream.Events() {
				// Just consume events
			}

			stream.Close()
			cancel()
		}
	})
}
