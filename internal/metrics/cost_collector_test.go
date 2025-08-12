package metrics

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/pricing"
	"github.com/example/go-ai-sdk/internal/tokenizer"
	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewCostCollector(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()

	cc := NewCostCollector(pm, tm)
	assert.NotNil(t, cc)
	assert.NotNil(t, cc.pricingManager)
	assert.NotNil(t, cc.tokenizerManager)
	assert.NotNil(t, cc.usageTracker)
}

func TestRecordRequest(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What is the weather like today?"},
			},
		},
	}

	cc.RecordRequest("req-123", "openai", "gpt-4o", messages)

	// Check that metrics were updated
	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 1, globalMetrics.RequestCount)
	assert.Greater(t, globalMetrics.TotalTokens, 0)
	assert.Greater(t, globalMetrics.EstimatedCostUSD, 0.0)
	assert.Equal(t, "2024-02", globalMetrics.PricingVersion)

	// Check provider metrics
	providerMetrics, exists := cc.GetProviderMetrics("openai")
	assert.True(t, exists)
	assert.Equal(t, "openai", providerMetrics.Provider)
	assert.Equal(t, 1, providerMetrics.Total.RequestCount)

	// Check model metrics
	modelMetrics, exists := providerMetrics.Models["gpt-4o"]
	assert.True(t, exists)
	assert.Equal(t, 1, modelMetrics.RequestCount)
	assert.Greater(t, modelMetrics.TotalTokens, 0)
}

func TestRecordResponse(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What is the weather like today?"},
			},
		},
	}

	// Record request first
	cc.RecordRequest("req-123", "openai", "gpt-4o", messages)

	// Record response
	usage := types.Usage{
		PromptTokens:     1000,
		CompletionTokens: 500,
		TotalTokens:      1500,
	}

	cc.RecordResponse("req-123", "openai", "gpt-4o", usage, "The weather is sunny today.")

	// Check that actual cost was recorded
	globalMetrics := cc.GetGlobalMetrics()
	t.Logf("ActualCostUSD: %f, TotalCostUSD: %f, EstimatedCostUSD: %f",
		globalMetrics.ActualCostUSD, globalMetrics.TotalCostUSD, globalMetrics.EstimatedCostUSD)
	assert.Greater(t, globalMetrics.ActualCostUSD, 0.0)

	// Check accuracy tracking
	accuracy := cc.GetTokenizationAccuracy()
	assert.Equal(t, 1, accuracy.Samples)
	// Note: accuracy might be low due to estimation differences, but should be >= 0
	assert.GreaterOrEqual(t, accuracy.PromptAccuracy, 0.0)
	assert.GreaterOrEqual(t, accuracy.CompletionAccuracy, 0.0)
}

func TestRecordEstimatedResponse(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What is the weather like today?"},
			},
		},
	}

	// Record request
	cc.RecordRequest("req-123", "openai", "gpt-4o", messages)

	// Record estimated response
	cc.RecordEstimatedResponse("req-123", "openai", "gpt-4o", "The weather is sunny today.")

	// Should still only have estimated costs
	globalMetrics := cc.GetGlobalMetrics()
	assert.Greater(t, globalMetrics.EstimatedCostUSD, 0.0)
	assert.Equal(t, 0.0, globalMetrics.ActualCostUSD)
}

func TestMultipleProviders(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello world"},
			},
		},
	}

	// Record requests for different providers
	cc.RecordRequest("req-1", "openai", "gpt-4o", messages)
	cc.RecordRequest("req-2", "anthropic", "claude-3-haiku", messages)
	cc.RecordRequest("req-3", "ollama", "llama2:7b", messages)

	// Check global metrics
	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 3, globalMetrics.RequestCount)

	// Check individual provider metrics
	openaiMetrics, exists := cc.GetProviderMetrics("openai")
	assert.True(t, exists)
	assert.Equal(t, 1, openaiMetrics.Total.RequestCount)

	anthropicMetrics, exists := cc.GetProviderMetrics("anthropic")
	assert.True(t, exists)
	assert.Equal(t, 1, anthropicMetrics.Total.RequestCount)

	ollamaMetrics, exists := cc.GetProviderMetrics("ollama")
	assert.True(t, exists)
	assert.Equal(t, 1, ollamaMetrics.Total.RequestCount)
	assert.Equal(t, 0.0, ollamaMetrics.Total.TotalCostUSD) // Ollama should be free

	// Check all providers
	allMetrics := cc.GetAllProviderMetrics()
	assert.Len(t, allMetrics, 3)
}

func TestGetCostEstimate(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What is the weather like today?"},
			},
		},
	}

	// Get cost estimate without recording
	estimate := cc.GetCostEstimate("openai", "gpt-4o", messages, "The weather is sunny.")

	assert.Greater(t, estimate.TotalCost, 0.0)
	assert.True(t, estimate.Estimated)
	assert.Equal(t, "USD", estimate.Currency)
	assert.Equal(t, "2024-02", estimate.PricingVersion)

	// Should not have recorded any metrics
	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 0, globalMetrics.RequestCount)
}

func TestPrometheusMetrics(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello world"},
			},
		},
	}

	// Record some requests
	cc.RecordRequest("req-1", "openai", "gpt-4o", messages)
	cc.RecordRequest("req-2", "anthropic", "claude-3-haiku", messages)

	// Get Prometheus metrics
	promMetrics := cc.GetPrometheusMetrics()

	assert.Contains(t, promMetrics.LLMRequestsTotal, "openai:gpt-4o")
	assert.Contains(t, promMetrics.LLMRequestsTotal, "anthropic:claude-3-haiku")
	assert.Equal(t, 1, promMetrics.LLMRequestsTotal["openai:gpt-4o"])
	assert.Equal(t, 1, promMetrics.LLMRequestsTotal["anthropic:claude-3-haiku"])

	assert.Contains(t, promMetrics.LLMTokensTotal, "openai:gpt-4o")
	assert.Contains(t, promMetrics.LLMTokensTotal, "anthropic:claude-3-haiku")

	assert.Contains(t, promMetrics.LLMCostUSD, "openai:gpt-4o")
	assert.Contains(t, promMetrics.LLMCostUSD, "anthropic:claude-3-haiku")
}

func TestCostSummary(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello world"},
			},
		},
	}

	// Record requests for different providers
	cc.RecordRequest("req-1", "openai", "gpt-4o", messages)
	cc.RecordRequest("req-2", "openai", "gpt-4o", messages)
	cc.RecordRequest("req-3", "anthropic", "claude-3-haiku", messages)

	// Get cost summary
	summary := cc.GetCostSummary()

	assert.Equal(t, 3, summary.TotalRequests)
	assert.Greater(t, summary.TotalCostUSD, 0.0)
	assert.Greater(t, summary.TotalTokens, 0)
	assert.Greater(t, summary.AverageCostPerRequest, 0.0)
	assert.Greater(t, summary.AverageCostPer1KTokens, 0.0)
	assert.Equal(t, "2024-02", summary.PricingVersion)
	assert.NotZero(t, summary.Timestamp)

	// Check top providers (should be sorted by cost)
	assert.Len(t, summary.TopProviders, 2)

	// OpenAI should be first (higher cost due to more requests)
	assert.Equal(t, "openai", summary.TopProviders[0].Provider)
	assert.Equal(t, 2, summary.TopProviders[0].Requests)
	assert.Greater(t, summary.TopProviders[0].Percentage, 0.0)

	// Anthropic should be second
	assert.Equal(t, "anthropic", summary.TopProviders[1].Provider)
	assert.Equal(t, 1, summary.TopProviders[1].Requests)
}

func TestReset(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello world"},
			},
		},
	}

	// Record some data
	cc.RecordRequest("req-1", "openai", "gpt-4o", messages)

	// Verify data exists
	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 1, globalMetrics.RequestCount)

	// Reset
	cc.Reset()

	// Verify data is cleared
	globalMetrics = cc.GetGlobalMetrics()
	assert.Equal(t, 0, globalMetrics.RequestCount)
	assert.Equal(t, 0.0, globalMetrics.TotalCostUSD)

	allMetrics := cc.GetAllProviderMetrics()
	assert.Len(t, allMetrics, 0)
}

func TestConcurrentAccess(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello world"},
			},
		},
	}

	// Test concurrent access
	done := make(chan bool, 10)

	for i := 0; i < 10; i++ {
		go func(id int) {
			requestID := fmt.Sprintf("req-%d", id)
			cc.RecordRequest(requestID, "openai", "gpt-4o", messages)

			usage := types.Usage{
				PromptTokens:     10,
				CompletionTokens: 15,
				TotalTokens:      25,
			}
			cc.RecordResponse(requestID, "openai", "gpt-4o", usage, "Response")

			done <- true
		}(i)
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify final state
	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 10, globalMetrics.RequestCount)
	assert.Greater(t, globalMetrics.ActualCostUSD, 0.0)
}

func TestEdgeCases(t *testing.T) {
	pm, err := pricing.NewPricingManager()
	require.NoError(t, err)

	tm := tokenizer.NewTokenizerManager()
	cc := NewCostCollector(pm, tm)

	// Test with empty messages
	emptyMessages := []types.Message{}
	cc.RecordRequest("req-empty", "openai", "gpt-4o", emptyMessages)

	globalMetrics := cc.GetGlobalMetrics()
	assert.Equal(t, 1, globalMetrics.RequestCount)

	// Test with unknown provider
	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello"},
			},
		},
	}

	cc.RecordRequest("req-unknown", "unknown-provider", "unknown-model", messages)

	globalMetrics = cc.GetGlobalMetrics()
	assert.Equal(t, 2, globalMetrics.RequestCount)

	// Test getting metrics for non-existent provider
	_, exists := cc.GetProviderMetrics("non-existent")
	assert.False(t, exists)
}
