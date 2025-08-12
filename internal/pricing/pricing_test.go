package pricing

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewPricingManager(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)
	assert.NotNil(t, pm)

	// Should have loaded embedded tables
	versions := pm.GetAvailableVersions()
	assert.Contains(t, versions, "2024-01")
	assert.Contains(t, versions, "2024-02")

	// Current version should be the latest
	assert.Equal(t, "2024-02", pm.GetCurrentVersion())
}

func TestCalculateCost(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	tests := []struct {
		name     string
		usage    types.TokenUsage
		expected types.CostEstimate
	}{
		{
			name: "OpenAI GPT-4o cost calculation",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "gpt-4o",
				Provider:         "openai",
			},
			expected: types.CostEstimate{
				PromptCost:     0.005,  // 1000/1000 * 0.005
				CompletionCost: 0.0075, // 500/1000 * 0.015
				TotalCost:      0.0125, // 0.005 + 0.0075
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-02",
			},
		},
		{
			name: "Anthropic Claude-3-haiku cost calculation",
			usage: types.TokenUsage{
				PromptTokens:     2000,
				CompletionTokens: 1000,
				Model:            "claude-3-haiku",
				Provider:         "anthropic",
			},
			expected: types.CostEstimate{
				PromptCost:     0.0005,  // 2000/1000 * 0.00025
				CompletionCost: 0.00125, // 1000/1000 * 0.00125
				TotalCost:      0.00175, // 0.0005 + 0.00125
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-02",
			},
		},
		{
			name: "Ollama wildcard pricing",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "llama2:7b",
				Provider:         "ollama",
			},
			expected: types.CostEstimate{
				PromptCost:     0.0,
				CompletionCost: 0.0,
				TotalCost:      0.0,
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-02",
			},
		},
		{
			name: "Unknown provider returns zero cost",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "unknown-model",
				Provider:         "unknown-provider",
			},
			expected: types.CostEstimate{
				PromptCost:     0.0,
				CompletionCost: 0.0,
				TotalCost:      0.0,
				Currency:       "USD",
				Estimated:      true,
				PricingVersion: "2024-02",
			},
		},
		{
			name: "Unknown model for known provider returns zero cost",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "unknown-model",
				Provider:         "openai",
			},
			expected: types.CostEstimate{
				PromptCost:     0.0,
				CompletionCost: 0.0,
				TotalCost:      0.0,
				Currency:       "USD",
				Estimated:      true,
				PricingVersion: "2024-02",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := pm.CalculateCost(tt.usage)
			assert.Equal(t, tt.expected.PromptCost, result.PromptCost)
			assert.Equal(t, tt.expected.CompletionCost, result.CompletionCost)
			assert.Equal(t, tt.expected.TotalCost, result.TotalCost)
			assert.Equal(t, tt.expected.Currency, result.Currency)
			assert.Equal(t, tt.expected.Estimated, result.Estimated)
			assert.Equal(t, tt.expected.PricingVersion, result.PricingVersion)
		})
	}
}

func TestCalculateCostWithVersion(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	usage := types.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
		Model:            "gpt-4o",
		Provider:         "openai",
	}

	// Test with specific version
	result := pm.CalculateCostWithVersion(usage, "2024-01")
	assert.Equal(t, "2024-01", result.PricingVersion)
	assert.Equal(t, 0.005, result.PromptCost)
	assert.Equal(t, 0.0075, result.CompletionCost)

	// Test with non-existent version (should fallback to current)
	result = pm.CalculateCostWithVersion(usage, "2024-99")
	assert.Equal(t, "2024-02", result.PricingVersion)
}

func TestSetCurrentVersion(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	// Test setting valid version
	err = pm.SetCurrentVersion("2024-01")
	assert.NoError(t, err)
	assert.Equal(t, "2024-01", pm.GetCurrentVersion())

	// Test setting invalid version
	err = pm.SetCurrentVersion("2024-99")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	// Current version should remain unchanged
	assert.Equal(t, "2024-01", pm.GetCurrentVersion())
}

func TestLoadCustomTable(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	customTable := PricingTable{
		Version:  "custom-2024",
		Currency: "USD",
		Providers: map[string]ProviderPricing{
			"custom-provider": {
				Models: map[string]ModelPricing{
					"custom-model": {
						PromptCostPer1K:     0.001,
						CompletionCostPer1K: 0.002,
					},
				},
			},
		},
	}

	data, err := json.Marshal(customTable)
	require.NoError(t, err)

	err = pm.LoadCustomTable(data)
	assert.NoError(t, err)

	// Verify the custom table was loaded
	versions := pm.GetAvailableVersions()
	assert.Contains(t, versions, "custom-2024")

	// Test cost calculation with custom table
	err = pm.SetCurrentVersion("custom-2024")
	require.NoError(t, err)

	usage := types.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
		Model:            "custom-model",
		Provider:         "custom-provider",
	}

	result := pm.CalculateCost(usage)
	assert.Equal(t, 0.001, result.PromptCost)
	assert.Equal(t, 0.001, result.CompletionCost) // 500/1000 * 0.002
	assert.Equal(t, 0.002, result.TotalCost)
	assert.Equal(t, "custom-2024", result.PricingVersion)
}

func TestLoadCustomTableInvalid(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	// Test invalid JSON
	err = pm.LoadCustomTable([]byte("invalid json"))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")

	// Test missing version
	customTable := PricingTable{
		Currency:  "USD",
		Providers: map[string]ProviderPricing{},
	}
	data, err := json.Marshal(customTable)
	require.NoError(t, err)

	err = pm.LoadCustomTable(data)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "version is required")
}

func TestGetModelPricing(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	// Test exact model match
	pricing, version, err := pm.GetModelPricing("openai", "gpt-4o")
	assert.NoError(t, err)
	assert.Equal(t, "2024-02", version)
	assert.Equal(t, 0.005, pricing.PromptCostPer1K)
	assert.Equal(t, 0.015, pricing.CompletionCostPer1K)

	// Test wildcard match
	pricing, version, err = pm.GetModelPricing("ollama", "any-model")
	assert.NoError(t, err)
	assert.Equal(t, "2024-02", version)
	assert.Equal(t, 0.0, pricing.PromptCostPer1K)
	assert.Equal(t, 0.0, pricing.CompletionCostPer1K)

	// Test unknown provider
	_, _, err = pm.GetModelPricing("unknown", "model")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "provider unknown not found")

	// Test unknown model for known provider
	_, _, err = pm.GetModelPricing("openai", "unknown-model")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "model unknown-model not found")
}

func TestConvertCurrency(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	// Test USD to USD (should work)
	result, err := pm.ConvertCurrency(10.0, "USD", "USD")
	assert.NoError(t, err)
	assert.Equal(t, 10.0, result)

	// Test non-USD currencies (should fail in MVP)
	_, err = pm.ConvertCurrency(10.0, "EUR", "USD")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "currency conversion not supported")

	_, err = pm.ConvertCurrency(10.0, "USD", "EUR")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "currency conversion not supported")
}

func TestCaseInsensitiveProvider(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	usage := types.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
		Model:            "gpt-4o",
		Provider:         "OpenAI", // Mixed case
	}

	result := pm.CalculateCost(usage)
	assert.Equal(t, 0.005, result.PromptCost)
	assert.Equal(t, 0.0075, result.CompletionCost)
	assert.Equal(t, 0.0125, result.TotalCost)
}

func TestPricingVersionTagging(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	usage := types.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
		Model:            "gpt-4o",
		Provider:         "openai",
	}

	// Test that pricing version is always included in results
	result := pm.CalculateCost(usage)
	assert.NotEmpty(t, result.PricingVersion)
	assert.Equal(t, pm.GetCurrentVersion(), result.PricingVersion)

	// Test with specific version
	result = pm.CalculateCostWithVersion(usage, "2024-01")
	assert.Equal(t, "2024-01", result.PricingVersion)
}

func TestEdgeCases(t *testing.T) {
	pm, err := NewPricingManager()
	require.NoError(t, err)

	// Test zero tokens
	usage := types.TokenUsage{
		PromptTokens:     0,
		CompletionTokens: 0,
		Model:            "gpt-4o",
		Provider:         "openai",
	}

	result := pm.CalculateCost(usage)
	assert.Equal(t, 0.0, result.PromptCost)
	assert.Equal(t, 0.0, result.CompletionCost)
	assert.Equal(t, 0.0, result.TotalCost)

	// Test very large token counts
	usage = types.TokenUsage{
		PromptTokens:     1000000,
		CompletionTokens: 500000,
		Model:            "gpt-4o",
		Provider:         "openai",
	}

	result = pm.CalculateCost(usage)
	assert.Equal(t, 5.0, result.PromptCost)     // 1000000/1000 * 0.005
	assert.Equal(t, 7.5, result.CompletionCost) // 500000/1000 * 0.015
	assert.Equal(t, 12.5, result.TotalCost)
}
