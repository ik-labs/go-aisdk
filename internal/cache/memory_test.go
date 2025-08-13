package cache

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemoryStore_GetSet(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	ctx := context.Background()
	key := "test-key"
	value := []byte("test-value")
	ttl := time.Minute

	// Get non-existent key
	_, err := store.Get(ctx, key)
	assert.Equal(t, ErrNotFound, err)

	// Set value
	err = store.Set(ctx, key, value, ttl)
	require.NoError(t, err)

	// Get value
	retrieved, err := store.Get(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, value, retrieved)

	// Verify it's a copy (modifying retrieved shouldn't affect stored value)
	retrieved[0] = 'X'
	retrieved2, err := store.Get(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, value, retrieved2)
	assert.NotEqual(t, retrieved, retrieved2)
}

func TestMemoryStore_Delete(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	ctx := context.Background()
	key := "test-key"
	value := []byte("test-value")

	// Set value
	err := store.Set(ctx, key, value, time.Minute)
	require.NoError(t, err)

	// Verify it exists
	_, err = store.Get(ctx, key)
	require.NoError(t, err)

	// Delete value
	err = store.Delete(ctx, key)
	require.NoError(t, err)

	// Verify it's gone
	_, err = store.Get(ctx, key)
	assert.Equal(t, ErrNotFound, err)
}

func TestMemoryStore_Expiration(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	ctx := context.Background()
	key := "test-key"
	value := []byte("test-value")
	ttl := 50 * time.Millisecond

	// Set value with short TTL
	err := store.Set(ctx, key, value, ttl)
	require.NoError(t, err)

	// Should be available immediately
	_, err = store.Get(ctx, key)
	require.NoError(t, err)

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Should be expired
	_, err = store.Get(ctx, key)
	assert.Equal(t, ErrNotFound, err)
}

func TestMemoryStore_Cleanup(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	ctx := context.Background()
	ttl := 50 * time.Millisecond

	// Add multiple entries with short TTL
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("key-%d", i)
		value := []byte(fmt.Sprintf("value-%d", i))
		err := store.Set(ctx, key, value, ttl)
		require.NoError(t, err)
	}

	// Verify all entries exist
	assert.Equal(t, 10, store.Size())

	// Wait for expiration and cleanup
	time.Sleep(150 * time.Millisecond)

	// Size should eventually be 0 after cleanup
	// Note: cleanup runs every minute, but expired entries are filtered out on access
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("key-%d", i)
		_, err := store.Get(ctx, key)
		assert.Equal(t, ErrNotFound, err)
	}
}

func TestMemoryStore_ConcurrentAccess(t *testing.T) {
	store := NewMemoryStore()
	defer store.Close()

	ctx := context.Background()
	const numGoroutines = 100
	const numOperations = 10

	// Launch multiple goroutines performing concurrent operations
	done := make(chan bool, numGoroutines)

	for g := 0; g < numGoroutines; g++ {
		go func(goroutineID int) {
			defer func() { done <- true }()

			for i := 0; i < numOperations; i++ {
				key := fmt.Sprintf("key-%d-%d", goroutineID, i)
				value := []byte(fmt.Sprintf("value-%d-%d", goroutineID, i))

				// Set
				err := store.Set(ctx, key, value, time.Minute)
				assert.NoError(t, err)

				// Get
				retrieved, err := store.Get(ctx, key)
				assert.NoError(t, err)
				assert.Equal(t, value, retrieved)

				// Delete
				err = store.Delete(ctx, key)
				assert.NoError(t, err)

				// Verify deleted
				_, err = store.Get(ctx, key)
				assert.Equal(t, ErrNotFound, err)
			}
		}(g)
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
}

func TestMemoryStore_Close(t *testing.T) {
	store := NewMemoryStore()

	ctx := context.Background()
	key := "test-key"
	value := []byte("test-value")

	// Set some data
	err := store.Set(ctx, key, value, time.Minute)
	require.NoError(t, err)

	// Verify data exists
	assert.Equal(t, 1, store.Size())

	// Close store
	err = store.Close()
	require.NoError(t, err)

	// Data should be cleared
	assert.Equal(t, 0, store.Size())
}
