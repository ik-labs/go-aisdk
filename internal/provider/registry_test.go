package provider

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// MockProvider implements the Provider interface for testing
type MockProvider struct {
	name         string
	models       []string
	capabilities Capabilities
}

// NewMockProvider creates a new mock provider
func NewMockProvider(name string, models []string, capabilities Capabilities) *MockProvider {
	return &MockProvider{
		name:         name,
		models:       models,
		capabilities: capabilities,
	}
}

func (m *MockProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	return &types.ChatResponse{
		ID:    "mock-response-id",
		Model: req.Model,
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Mock response"},
				},
			},
		},
		Usage: types.Usage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
		Cost: types.Cost{
			USD:       0.001,
			Estimated: true,
			Version:   "1.0.0",
		},
	}, nil
}

func (m *MockProvider) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
	events := make(chan types.StreamEvent, 1)
	close(events) // Empty stream for basic testing
	return NewStream(events, nil), nil
}

func (m *MockProvider) Capabilities() Capabilities {
	return m.capabilities
}

func (m *MockProvider) Cost(usage types.TokenUsage) types.CostEstimate {
	promptCost := float64(usage.PromptTokens) * 0.0001
	completionCost := float64(usage.CompletionTokens) * 0.0002

	return types.CostEstimate{
		PromptCost:     promptCost,
		CompletionCost: completionCost,
		TotalCost:      promptCost + completionCost,
		Currency:       "USD",
		Estimated:      true,
		PricingVersion: "1.0.0",
	}
}

func (m *MockProvider) Name() string {
	return m.name
}

func (m *MockProvider) Models() []string {
	return m.models
}

func TestRegistry_Register(t *testing.T) {
	registry := NewRegistry()
	provider := &MockProvider{
		name:   "test-provider",
		models: []string{"model1", "model2"},
		capabilities: Capabilities{
			Tools:    true,
			JSONMode: true,
		},
	}

	err := registry.Register("test", provider)
	require.NoError(t, err)

	// Test duplicate registration
	err = registry.Register("test", provider)
	require.Error(t, err)
	assert.True(t, types.IsErrorCode(err, types.ErrInvalidParams))
}

func TestRegistry_Get(t *testing.T) {
	registry := NewRegistry()
	provider := &MockProvider{name: "test-provider"}

	// Test getting non-existent provider
	_, err := registry.Get("nonexistent")
	require.Error(t, err)
	assert.True(t, types.IsErrorCode(err, types.ErrInvalidParams))

	// Register and get provider
	err = registry.Register("test", provider)
	require.NoError(t, err)

	retrieved, err := registry.Get("test")
	require.NoError(t, err)
	assert.Equal(t, provider, retrieved)
}

func TestRegistry_List(t *testing.T) {
	registry := NewRegistry()

	// Empty registry
	names := registry.List()
	assert.Empty(t, names)

	// Add providers
	provider1 := &MockProvider{name: "provider1"}
	provider2 := &MockProvider{name: "provider2"}

	err := registry.Register("test1", provider1)
	require.NoError(t, err)

	err = registry.Register("test2", provider2)
	require.NoError(t, err)

	names = registry.List()
	assert.Len(t, names, 2)
	assert.Contains(t, names, "test1")
	assert.Contains(t, names, "test2")
}

func TestRegistry_GetCapabilities(t *testing.T) {
	registry := NewRegistry()
	capabilities := Capabilities{
		Tools:             true,
		JSONMode:          false,
		Vision:            true,
		ParallelToolCalls: false,
		MaxTokens:         4096,
		StreamGranularity: "token",
	}

	provider := &MockProvider{
		name:         "test-provider",
		capabilities: capabilities,
	}

	err := registry.Register("test", provider)
	require.NoError(t, err)

	caps, err := registry.GetCapabilities("test")
	require.NoError(t, err)
	assert.Equal(t, capabilities, caps)

	// Test non-existent provider
	_, err = registry.GetCapabilities("nonexistent")
	require.Error(t, err)
	assert.True(t, types.IsErrorCode(err, types.ErrInvalidParams))
}

func TestRegistry_Unregister(t *testing.T) {
	registry := NewRegistry()
	provider := &MockProvider{name: "test-provider"}

	// Test unregistering non-existent provider
	err := registry.Unregister("nonexistent")
	require.Error(t, err)
	assert.True(t, types.IsErrorCode(err, types.ErrInvalidParams))

	// Register and unregister provider
	err = registry.Register("test", provider)
	require.NoError(t, err)

	err = registry.Unregister("test")
	require.NoError(t, err)

	// Verify provider is gone
	_, err = registry.Get("test")
	require.Error(t, err)
	assert.True(t, types.IsErrorCode(err, types.ErrInvalidParams))
}
