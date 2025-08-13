package cache

import (
	"testing"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestHasher_Hash(t *testing.T) {
	hasher := &RequestHasher{}

	req1 := CacheableRequest{
		Provider:        "openai",
		Model:           "gpt-4",
		Messages:        []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		Temperature:     0.7,
		TenantID:        "test-tenant",
		PolicyVersion:   "v1",
		PolicyDigest:    "abc123",
		CapabilityFlags: map[string]bool{"tools": true, "json_mode": false},
	}

	req2 := CacheableRequest{
		Provider:        "openai",
		Model:           "gpt-4",
		Messages:        []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		Temperature:     0.7,
		TenantID:        "test-tenant",
		PolicyVersion:   "v1",
		PolicyDigest:    "abc123",
		CapabilityFlags: map[string]bool{"json_mode": false, "tools": true}, // Different order
	}

	hash1, err := hasher.Hash(req1)
	require.NoError(t, err)

	hash2, err := hasher.Hash(req2)
	require.NoError(t, err)

	// Hashes should be identical despite different capability flag ordering
	assert.Equal(t, hash1, hash2)
	assert.NotEmpty(t, hash1)
	assert.Len(t, hash1, 64) // SHA-256 hex string length
}

func TestRequestHasher_HashDifferentRequests(t *testing.T) {
	hasher := &RequestHasher{}

	baseReq := CacheableRequest{
		Provider:        "openai",
		Model:           "gpt-4",
		Messages:        []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		Temperature:     0.7,
		TenantID:        "test-tenant",
		PolicyVersion:   "v1",
		PolicyDigest:    "abc123",
		CapabilityFlags: map[string]bool{"tools": true},
	}

	// Different provider
	req1 := baseReq
	req1.Provider = "anthropic"

	// Different model
	req2 := baseReq
	req2.Model = "gpt-3.5-turbo"

	// Different message
	req3 := baseReq
	req3.Messages = []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hi there"}}}}

	// Different temperature
	req4 := baseReq
	req4.Temperature = 0.8

	// Different tenant
	req5 := baseReq
	req5.TenantID = "different-tenant"

	baseHash, err := hasher.Hash(baseReq)
	require.NoError(t, err)

	hash1, err := hasher.Hash(req1)
	require.NoError(t, err)
	assert.NotEqual(t, baseHash, hash1)

	hash2, err := hasher.Hash(req2)
	require.NoError(t, err)
	assert.NotEqual(t, baseHash, hash2)

	hash3, err := hasher.Hash(req3)
	require.NoError(t, err)
	assert.NotEqual(t, baseHash, hash3)

	hash4, err := hasher.Hash(req4)
	require.NoError(t, err)
	assert.NotEqual(t, baseHash, hash4)

	hash5, err := hasher.Hash(req5)
	require.NoError(t, err)
	assert.NotEqual(t, baseHash, hash5)
}

func TestRequestHasher_HashToolSchemas(t *testing.T) {
	hasher := &RequestHasher{}

	tools1 := []types.ToolDefinition{
		{Name: "tool1", Description: "First tool", Schema: map[string]interface{}{"type": "object"}},
		{Name: "tool2", Description: "Second tool", Schema: map[string]interface{}{"type": "string"}},
	}

	tools2 := []types.ToolDefinition{
		{Name: "tool2", Description: "Second tool", Schema: map[string]interface{}{"type": "string"}},
		{Name: "tool1", Description: "First tool", Schema: map[string]interface{}{"type": "object"}},
	}

	hash1 := hasher.HashToolSchemas(tools1)
	hash2 := hasher.HashToolSchemas(tools2)

	// Hashes should be identical despite different ordering
	assert.Equal(t, hash1, hash2)
	assert.NotEmpty(t, hash1)

	// Empty tools should return empty hash
	emptyHash := hasher.HashToolSchemas([]types.ToolDefinition{})
	assert.Empty(t, emptyHash)

	nilHash := hasher.HashToolSchemas(nil)
	assert.Empty(t, nilHash)
}

func TestRequestHasher_NormalizeRequest(t *testing.T) {
	hasher := &RequestHasher{}

	req := CacheableRequest{
		Provider:    "openai",
		Model:       "gpt-4",
		Temperature: 0.7234567, // High precision
		TopP:        0.9876543, // High precision
		CapabilityFlags: map[string]bool{
			"z_last":   true,
			"a_first":  false,
			"m_middle": true,
		},
	}

	normalized := hasher.normalizeRequest(req)

	// Temperature and TopP should be rounded to 3 decimal places
	assert.Equal(t, 0.723, normalized.Temperature)
	assert.Equal(t, 0.987, normalized.TopP)

	// Capability flags should be present (ordering is handled during JSON marshaling)
	assert.Equal(t, req.CapabilityFlags, normalized.CapabilityFlags)
}

func TestRequestHasher_ConsistentHashing(t *testing.T) {
	hasher := &RequestHasher{}

	req := CacheableRequest{
		Provider:        "openai",
		Model:           "gpt-4",
		Messages:        []types.Message{{Role: "user", Content: []types.Content{{Type: "text", Data: "Hello"}}}},
		Temperature:     0.7,
		TenantID:        "test-tenant",
		PolicyVersion:   "v1",
		PolicyDigest:    "abc123",
		CapabilityFlags: map[string]bool{"tools": true, "json_mode": false},
	}

	// Generate multiple hashes for the same request
	hashes := make([]string, 10)
	for i := 0; i < 10; i++ {
		hash, err := hasher.Hash(req)
		require.NoError(t, err)
		hashes[i] = hash
	}

	// All hashes should be identical
	for i := 1; i < len(hashes); i++ {
		assert.Equal(t, hashes[0], hashes[i], "Hash %d should equal hash 0", i)
	}
}
