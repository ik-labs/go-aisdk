package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdempotencyManager(t *testing.T) {
	im := NewIdempotencyManager()
	defer im.Close()

	tenantID := "test-tenant"
	key := "test-key"
	requestBody := []byte(`{"message": "hello"}`)
	response := []byte(`{"response": "world"}`)

	t.Run("stores and retrieves idempotency key", func(t *testing.T) {
		// Store response
		stored := im.Store(tenantID, key, requestBody, response)
		require.NotNil(t, stored)

		assert.Equal(t, key, stored.Key)
		assert.Equal(t, tenantID, stored.TenantID)
		assert.Equal(t, response, stored.Response)
		assert.NotEmpty(t, stored.Hash)

		// Retrieve response
		retrieved, found := im.Get(tenantID, key, requestBody)
		assert.True(t, found)
		assert.Equal(t, stored.Key, retrieved.Key)
		assert.Equal(t, stored.Response, retrieved.Response)
	})

	t.Run("returns false for non-existent key", func(t *testing.T) {
		_, found := im.Get(tenantID, "non-existent", requestBody)
		assert.False(t, found)
	})

	t.Run("returns false for different request body", func(t *testing.T) {
		// Store with one body
		im.Store(tenantID, "body-test", []byte(`{"a": 1}`), response)

		// Try to retrieve with different body
		_, found := im.Get(tenantID, "body-test", []byte(`{"a": 2}`))
		assert.False(t, found, "Should not match different request body")
	})

	t.Run("scopes keys by tenant", func(t *testing.T) {
		tenant1 := "tenant1"
		tenant2 := "tenant2"
		sameKey := "same-key"

		// Store for tenant1
		im.Store(tenant1, sameKey, requestBody, []byte(`{"tenant": "1"}`))

		// Store for tenant2
		im.Store(tenant2, sameKey, requestBody, []byte(`{"tenant": "2"}`))

		// Retrieve for tenant1
		retrieved1, found1 := im.Get(tenant1, sameKey, requestBody)
		assert.True(t, found1)
		assert.Contains(t, string(retrieved1.Response), `"tenant": "1"`)

		// Retrieve for tenant2
		retrieved2, found2 := im.Get(tenant2, sameKey, requestBody)
		assert.True(t, found2)
		assert.Contains(t, string(retrieved2.Response), `"tenant": "2"`)
	})

	t.Run("handles expired keys", func(t *testing.T) {
		// Create key that's already expired
		expiredKey := &IdempotencyKey{
			Key:       "expired-key",
			TenantID:  tenantID,
			Hash:      computeBodyHash(requestBody),
			Response:  response,
			CreatedAt: time.Now().Add(-2 * time.Hour),
			ExpiresAt: time.Now().Add(-1 * time.Hour), // Expired 1 hour ago
		}

		// Manually add to store
		compositeKey := tenantID + ":" + "expired-key"
		im.store[compositeKey] = expiredKey

		// Should not retrieve expired key
		_, found := im.Get(tenantID, "expired-key", requestBody)
		assert.False(t, found, "Should not retrieve expired key")
	})

	t.Run("get or store returns existing", func(t *testing.T) {
		// First call should store
		result1, existed1 := im.GetOrStore(tenantID, "get-or-store", requestBody, response)
		assert.False(t, existed1, "Should not exist initially")
		assert.NotNil(t, result1)

		// Second call should return existing
		result2, existed2 := im.GetOrStore(tenantID, "get-or-store", requestBody, response)
		assert.True(t, existed2, "Should exist on second call")
		assert.Equal(t, result1.Hash, result2.Hash)
	})

	t.Run("deletes keys", func(t *testing.T) {
		deleteKey := "delete-test"

		// Store key
		im.Store(tenantID, deleteKey, requestBody, response)

		// Verify it exists
		_, found := im.Get(tenantID, deleteKey, requestBody)
		assert.True(t, found)

		// Delete key
		im.Delete(tenantID, deleteKey)

		// Verify it's gone
		_, found = im.Get(tenantID, deleteKey, requestBody)
		assert.False(t, found)
	})

	t.Run("provides stats", func(t *testing.T) {
		stats := im.Stats()

		assert.Contains(t, stats, "total_keys")
		assert.Contains(t, stats, "expired_keys")
		assert.Contains(t, stats, "active_keys")

		totalKeys := stats["total_keys"].(int)
		expiredKeys := stats["expired_keys"].(int)
		activeKeys := stats["active_keys"].(int)

		assert.Equal(t, totalKeys, expiredKeys+activeKeys)
	})
}

func TestValidateIdempotencyKey(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid key",
			key:     "valid-key-123",
			wantErr: false,
		},
		{
			name:    "valid key with underscores",
			key:     "valid_key_123",
			wantErr: false,
		},
		{
			name:    "empty key",
			key:     "",
			wantErr: true,
			errMsg:  "cannot be empty",
		},
		{
			name:    "too long key",
			key:     string(make([]byte, 256)), // 256 characters
			wantErr: true,
			errMsg:  "too long",
		},
		{
			name:    "invalid character space",
			key:     "invalid key",
			wantErr: true,
			errMsg:  "invalid character",
		},
		{
			name:    "invalid character special",
			key:     "invalid@key",
			wantErr: true,
			errMsg:  "invalid character",
		},
		{
			name:    "valid alphanumeric",
			key:     "abc123XYZ",
			wantErr: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateIdempotencyKey(test.key)

			if test.wantErr {
				assert.Error(t, err)
				if test.errMsg != "" {
					assert.Contains(t, err.Error(), test.errMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestComputeBodyHash(t *testing.T) {
	t.Run("same body produces same hash", func(t *testing.T) {
		body := []byte(`{"message": "hello"}`)

		hash1 := computeBodyHash(body)
		hash2 := computeBodyHash(body)

		assert.Equal(t, hash1, hash2)
		assert.NotEmpty(t, hash1)
	})

	t.Run("different bodies produce different hashes", func(t *testing.T) {
		body1 := []byte(`{"message": "hello"}`)
		body2 := []byte(`{"message": "world"}`)

		hash1 := computeBodyHash(body1)
		hash2 := computeBodyHash(body2)

		assert.NotEqual(t, hash1, hash2)
	})

	t.Run("empty body produces hash", func(t *testing.T) {
		hash := computeBodyHash([]byte{})
		assert.NotEmpty(t, hash)
	})
}

func TestIdempotencyCleanup(t *testing.T) {
	im := NewIdempotencyManager()
	defer im.Close()

	tenantID := "test-tenant"

	// Add some expired keys manually
	now := time.Now()
	expiredKey := &IdempotencyKey{
		Key:       "expired",
		TenantID:  tenantID,
		Hash:      "hash1",
		Response:  []byte("response1"),
		CreatedAt: now.Add(-2 * time.Hour),
		ExpiresAt: now.Add(-1 * time.Hour),
	}

	activeKey := &IdempotencyKey{
		Key:       "active",
		TenantID:  tenantID,
		Hash:      "hash2",
		Response:  []byte("response2"),
		CreatedAt: now,
		ExpiresAt: now.Add(1 * time.Hour),
	}

	im.store[tenantID+":expired"] = expiredKey
	im.store[tenantID+":active"] = activeKey

	// Perform cleanup
	im.performCleanup()

	// Check that expired key is gone but active key remains
	_, expiredExists := im.store[tenantID+":expired"]
	_, activeExists := im.store[tenantID+":active"]

	assert.False(t, expiredExists, "Expired key should be removed")
	assert.True(t, activeExists, "Active key should remain")
}
