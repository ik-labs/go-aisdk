package provider

import (
	"context"
	"testing"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockProvider implements the Provider interface for testing
type MockProvider struct {
	name         string
	models       []string
	capabilities Capabilities
}

func (m *MockProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	return nil, nil
}

func (m *MockProvider) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
	return nil, nil
}

func (m *MockProvider) Capabilities() Capabilities {
	return m.capabilities
}

func (m *MockProvider) Cost(usage types.TokenUsage) types.CostEstimate {
	return types.CostEstimate{}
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