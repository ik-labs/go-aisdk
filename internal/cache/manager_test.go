package cache

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManager_Get(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	config := DefaultConfig()
	config.DefaultTTL = time.Minute

	manager := NewManager(store, config)
	defer manager.Close()

	req := CacheableRequest{
		Provider:        "openai",
		Model:           "gpt-4",
		Messages:        []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		Temperature:     0.7,
		TenantID:        "test-tenant",
		PolicyVersion:   "v1",
		PolicyDigest:    "abc123",
		CapabilityFlags: map[string]bool{"tools": true},
	}

	expectedResponse := &types.ChatResponse{
		ID:    "test-response",
		Model: "gpt-4",
		Messages: []types.Message{{
			Role:    "assistant",
			Content: []types.Content{{Type: "text", Data: "Hello there!"}},
		}},
		Usage: types.Usage{PromptTokens: 10, CompletionTokens: 15, TotalTokens: 25},
	}

	callCount := 0
	fn := func() (*types.ChatResponse, error) {
		callCount++
		return expectedResponse, nil
	}

	// First call should execute function and cache result
	result1, err := manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, expectedResponse, result1)
	assert.Equal(t, 1, callCount)

	// Second call should return cached result
	result2, err := manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, expectedResponse, result2)
	assert.Equal(t, 1, callCount) // Function should not be called again

	// Verify metrics
	metrics := manager.GetMetrics()
	assert.Equal(t, int64(1), metrics.Hits)
	assert.Equal(t, int64(1), metrics.Misses)
	assert.Equal(t, 0.5, metrics.HitRatio)
}

func TestManager_ConcurrentAccess(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	manager := NewManager(store, DefaultConfig())
	defer manager.Close()

	req := CacheableRequest{
		Provider:      "openai",
		Model:         "gpt-4",
		Messages:      []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		TenantID:      "test-tenant",
		PolicyVersion: "v1",
		PolicyDigest:  "abc123",
	}

	expectedResponse := &types.ChatResponse{
		ID:    "test-response",
		Model: "gpt-4",
	}

	var callCount int64
	fn := func() (*types.ChatResponse, error) {
		// Simulate some work
		time.Sleep(10 * time.Millisecond)
		callCount++
		return expectedResponse, nil
	}

	// Launch multiple concurrent requests
	const numGoroutines = 10
	var wg sync.WaitGroup
	results := make([]*types.ChatResponse, numGoroutines)
	errors := make([]error, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errors[idx] = manager.Get(context.Background(), req, fn)
		}(i)
	}

	wg.Wait()

	// All requests should succeed
	for i := 0; i < numGoroutines; i++ {
		require.NoError(t, errors[i])
		assert.Equal(t, expectedResponse, results[i])
	}

	// Function should only be called once due to singleflight
	assert.Equal(t, int64(1), callCount)
}

func TestManager_CacheExpiration(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	config := DefaultConfig()
	config.DefaultTTL = 50 * time.Millisecond

	manager := NewManager(store, config)
	defer manager.Close()

	req := CacheableRequest{
		Provider:      "openai",
		Model:         "gpt-4",
		Messages:      []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		TenantID:      "test-tenant",
		PolicyVersion: "v1",
		PolicyDigest:  "abc123",
	}

	expectedResponse := &types.ChatResponse{
		ID:    "test-response",
		Model: "gpt-4",
	}

	callCount := 0
	fn := func() (*types.ChatResponse, error) {
		callCount++
		return expectedResponse, nil
	}

	// First call
	_, err := manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 1, callCount)

	// Wait for cache to expire
	time.Sleep(100 * time.Millisecond)

	// Second call should execute function again
	_, err = manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 2, callCount)
}

func TestManager_DisabledCache(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	config := DefaultConfig()
	config.Enabled = false

	manager := NewManager(store, config)
	defer manager.Close()

	req := CacheableRequest{
		Provider:      "openai",
		Model:         "gpt-4",
		Messages:      []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		TenantID:      "test-tenant",
		PolicyVersion: "v1",
		PolicyDigest:  "abc123",
	}

	expectedResponse := &types.ChatResponse{
		ID:    "test-response",
		Model: "gpt-4",
	}

	callCount := 0
	fn := func() (*types.ChatResponse, error) {
		callCount++
		return expectedResponse, nil
	}

	// Both calls should execute function
	_, err := manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 1, callCount)

	_, err = manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 2, callCount)

	// Metrics should show no hits
	metrics := manager.GetMetrics()
	assert.Equal(t, int64(0), metrics.Hits)
	assert.Equal(t, int64(0), metrics.Misses)
}

func TestManager_SizeLimits(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	config := DefaultConfig()
	config.MaxKeySize = 10    // Very small limit
	config.MaxValueSize = 100 // Small limit

	manager := NewManager(store, config)
	defer manager.Close()

	// Request that will generate a large key
	req := CacheableRequest{
		Provider:      "openai-with-very-long-provider-name-that-exceeds-limits",
		Model:         "gpt-4-with-very-long-model-name-that-exceeds-limits",
		Messages:      []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		TenantID:      "test-tenant",
		PolicyVersion: "v1",
		PolicyDigest:  "abc123",
	}

	expectedResponse := &types.ChatResponse{
		ID:    "test-response",
		Model: "gpt-4",
	}

	callCount := 0
	fn := func() (*types.ChatResponse, error) {
		callCount++
		return expectedResponse, nil
	}

	// Both calls should execute function due to size limits
	_, err := manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 1, callCount)

	_, err = manager.Get(context.Background(), req, fn)
	require.NoError(t, err)
	assert.Equal(t, 2, callCount)

	// Should have errors in metrics
	metrics := manager.GetMetrics()
	assert.Greater(t, metrics.Errors, int64(0))
}

func TestToCacheableRequest(t *testing.T) {
	req := &types.ChatRequest{
		Messages: []types.Message{{
			Role:    "user",
			Content: []types.Content{{Type: "text", Data: "Hello"}},
		}},
		Model:       "gpt-4",
		MaxTokens:   100,
		Temperature: 0.7,
		TopP:        0.9,
		JSONMode:    true,
		Tools: []types.ToolDefinition{{
			Name:        "test_tool",
			Description: "A test tool",
			Schema:      map[string]interface{}{"type": "object"},
		}},
	}

	provider := "openai"
	tenantID := "test-tenant"
	policyVersion := "v1"
	policyDigest := "abc123"
	capabilityFlags := map[string]bool{"tools": true, "json_mode": true}

	cacheable := ToCacheableRequest(req, provider, tenantID, policyVersion, policyDigest, capabilityFlags)

	assert.Equal(t, provider, cacheable.Provider)
	assert.Equal(t, req.Model, cacheable.Model)
	assert.Equal(t, req.Messages, cacheable.Messages)
	assert.Equal(t, req.MaxTokens, cacheable.MaxTokens)
	assert.Equal(t, req.Temperature, cacheable.Temperature)
	assert.Equal(t, req.TopP, cacheable.TopP)
	assert.Equal(t, req.JSONMode, cacheable.JSONMode)
	assert.Equal(t, tenantID, cacheable.TenantID)
	assert.Equal(t, policyVersion, cacheable.PolicyVersion)
	assert.Equal(t, policyDigest, cacheable.PolicyDigest)
	assert.Equal(t, capabilityFlags, cacheable.CapabilityFlags)
	assert.NotEmpty(t, cacheable.ToolSchemasHash)
}

func TestIsStreamingRequest(t *testing.T) {
	// Non-streaming request
	req1 := &types.ChatRequest{Stream: false}
	assert.False(t, IsStreamingRequest(req1))

	// Streaming request
	req2 := &types.ChatRequest{Stream: true}
	assert.True(t, IsStreamingRequest(req2))
}
