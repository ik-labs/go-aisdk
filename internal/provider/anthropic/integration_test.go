package anthropic

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// TestRegistryIntegration tests the Anthropic adapter integration with the provider registry
func TestRegistryIntegration(t *testing.T) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY not set, skipping integration test")
	}

	// Create registry
	registry := provider.NewRegistry()

	// Register Anthropic adapter
	err := RegisterWithRegistry(registry, Config{
		APIKey: apiKey,
	})
	if err != nil {
		t.Fatalf("Failed to register Anthropic adapter: %v", err)
	}

	// Test provider is registered
	providers := registry.List()
	found := false
	for _, name := range providers {
		if name == "anthropic" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Anthropic provider not found in registry")
	}

	// Get provider from registry
	anthropicProvider, err := registry.Get("anthropic")
	if err != nil {
		t.Fatalf("Failed to get Anthropic provider from registry: %v", err)
	}

	// Test capabilities
	caps := anthropicProvider.Capabilities()
	if !caps.Tools {
		t.Error("Expected tools capability to be true")
	}
	if !caps.Vision {
		t.Error("Expected vision capability to be true")
	}
	if caps.ParallelToolCalls {
		t.Error("Expected parallel tool calls to be false for Anthropic")
	}

	// Test models
	models := anthropicProvider.Models()
	if len(models) == 0 {
		t.Error("Expected at least one model")
	}

	expectedModels := []string{
		"claude-3-5-sonnet-20241022",
		"claude-3-5-haiku-20241022",
		"claude-3-opus-20240229",
		"claude-3-sonnet-20240229",
		"claude-3-haiku-20240307",
	}

	for _, expected := range expectedModels {
		found := false
		for _, model := range models {
			if model == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected model %s not found in models list", expected)
		}
	}

	// Test actual API call through registry
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Say 'Integration test successful'"},
				},
			},
		},
		MaxTokens: 50,
		Metadata: types.RequestMetadata{
			RequestID: "integration-test-" + time.Now().Format("20060102150405"),
		},
	}

	response, err := anthropicProvider.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat request failed: %v", err)
	}

	if response.ID == "" {
		t.Error("Response ID should not be empty")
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

	if len(content) == 0 {
		t.Error("Response content should not be empty")
	}

	t.Logf("Integration test response: %s", content)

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

	if response.Cost.Estimated {
		t.Error("Expected actual cost, not estimated")
	}

	// Verify metadata
	if response.Metadata.Provider != "anthropic" {
		t.Errorf("Expected provider 'anthropic', got %s", response.Metadata.Provider)
	}

	if response.Metadata.RequestID != req.Metadata.RequestID {
		t.Errorf("Expected request ID %s, got %s", req.Metadata.RequestID, response.Metadata.RequestID)
	}
}

// TestStreamingIntegration tests streaming functionality through the registry
func TestStreamingIntegration(t *testing.T) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY not set, skipping streaming integration test")
	}

	// Create registry and register adapter
	registry := provider.NewRegistry()
	err := RegisterWithRegistry(registry, Config{
		APIKey: apiKey,
	})
	if err != nil {
		t.Fatalf("Failed to register Anthropic adapter: %v", err)
	}

	// Get provider
	anthropicProvider, err := registry.Get("anthropic")
	if err != nil {
		t.Fatalf("Failed to get Anthropic provider: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count from 1 to 5, one number per sentence."},
				},
			},
		},
		MaxTokens: 100,
		Metadata: types.RequestMetadata{
			RequestID: "streaming-integration-" + time.Now().Format("20060102150405"),
		},
	}

	stream, err := anthropicProvider.Stream(ctx, req)
	if err != nil {
		t.Fatalf("Failed to create stream: %v", err)
	}
	defer stream.Close()

	var tokenCount int
	var doneReceived bool
	var content string

	timeout := time.NewTimer(30 * time.Second)
	defer timeout.Stop()

	for {
		select {
		case event, ok := <-stream.Events():
			if !ok {
				goto streamEnd
			}

			timeout.Reset(30 * time.Second)

			switch event.Type {
			case types.EventTypeToken:
				tokenCount++
				if tokenEvent, ok := event.Data.(types.TokenEvent); ok {
					content += tokenEvent.Delta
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
				t.Errorf("Received error event: %v", event.Data)
				goto streamEnd

			case types.EventTypeHeartbeat:
				// Expected, ignore

			default:
				t.Logf("Received event type: %s", event.Type)
			}

		case <-timeout.C:
			t.Error("Timeout waiting for stream events")
			goto streamEnd

		case <-ctx.Done():
			t.Error("Context cancelled")
			goto streamEnd
		}
	}

streamEnd:
	if !doneReceived {
		t.Error("Stream ended without done event")
	}

	if tokenCount == 0 {
		t.Error("No tokens received in stream")
	}

	if len(content) == 0 {
		t.Error("No content received from stream")
	}

	if stream.Err() != nil {
		t.Errorf("Stream error: %v", stream.Err())
	}

	t.Logf("Streaming integration test completed: %d tokens, content: %s", tokenCount, content)
}

// TestCapabilityQuerying tests querying capabilities through the registry
func TestCapabilityQuerying(t *testing.T) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		t.Skip("ANTHROPIC_API_KEY not set, skipping capability querying test")
	}

	registry := provider.NewRegistry()
	err := RegisterWithRegistry(registry, Config{
		APIKey: apiKey,
	})
	if err != nil {
		t.Fatalf("Failed to register Anthropic adapter: %v", err)
	}

	// Test GetByCapability
	toolsRequired := provider.Capabilities{
		Tools: true,
	}

	providersWithTools := registry.GetByCapability(toolsRequired)
	found := false
	for _, info := range providersWithTools {
		if info.Name == "anthropic" {
			found = true
			if !info.Capabilities.Tools {
				t.Error("Anthropic should support tools")
			}
			break
		}
	}
	if !found {
		t.Error("Anthropic provider not found in tools-capable providers")
	}

	// Test GetByModel
	providersWithSonnet := registry.GetByModel("claude-3-5-sonnet-20241022")
	found = false
	for _, info := range providersWithSonnet {
		if info.Name == "anthropic" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Anthropic provider not found for Claude 3.5 Sonnet model")
	}

	// Test GetInfo
	info, err := registry.GetInfo("anthropic")
	if err != nil {
		t.Fatalf("Failed to get Anthropic provider info: %v", err)
	}

	if info.Name != "anthropic" {
		t.Errorf("Expected name 'anthropic', got %s", info.Name)
	}

	if !info.Registered {
		t.Error("Provider should be registered")
	}

	if len(info.Models) == 0 {
		t.Error("Provider should have models")
	}

	// Test ListAll
	allProviders := registry.ListAll()
	found = false
	for _, providerInfo := range allProviders {
		if providerInfo.Name == "anthropic" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Anthropic provider not found in all providers list")
	}
}

// BenchmarkRegistryIntegration benchmarks the registry integration
func BenchmarkRegistryIntegration(b *testing.B) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		b.Skip("ANTHROPIC_API_KEY not set, skipping benchmark")
	}

	registry := provider.NewRegistry()
	err := RegisterWithRegistry(registry, Config{
		APIKey: apiKey,
	})
	if err != nil {
		b.Fatalf("Failed to register Anthropic adapter: %v", err)
	}

	anthropicProvider, err := registry.Get("anthropic")
	if err != nil {
		b.Fatalf("Failed to get Anthropic provider: %v", err)
	}

	req := types.ChatRequest{
		Model: "claude-3-5-haiku-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		MaxTokens: 10,
		Metadata: types.RequestMetadata{
			RequestID: "benchmark-test",
		},
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err := anthropicProvider.Chat(ctx, req)
		cancel()
		if err != nil {
			b.Fatalf("Chat request failed: %v", err)
		}
	}
}
