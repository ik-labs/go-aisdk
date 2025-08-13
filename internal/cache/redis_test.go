package cache

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Note: These tests require a running Redis instance
// They can be skipped in CI if Redis is not available

func TestRedisStore_GetSet(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Redis tests in short mode")
	}

	// Try to connect to Redis
	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		DB:   1, // Use DB 1 for tests
	})

	// Test connection
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available: %v", err)
	}

	store := NewRedisStoreFromClient(client)
	defer store.Close()

	// Clean up test data
	defer client.FlushDB(ctx)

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
}

func TestRedisStore_Delete(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Redis tests in short mode")
	}

	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		DB:   1,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available: %v", err)
	}

	store := NewRedisStoreFromClient(client)
	defer store.Close()
	defer client.FlushDB(ctx)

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

func TestRedisStore_Expiration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping Redis tests in short mode")
	}

	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		DB:   1,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available: %v", err)
	}

	store := NewRedisStoreFromClient(client)
	defer store.Close()
	defer client.FlushDB(ctx)

	key := "test-key"
	value := []byte("test-value")
	ttl := 100 * time.Millisecond

	// Set value with short TTL
	err := store.Set(ctx, key, value, ttl)
	require.NoError(t, err)

	// Should be available immediately
	_, err = store.Get(ctx, key)
	require.NoError(t, err)

	// Wait for expiration
	time.Sleep(200 * time.Millisecond)

	// Should be expired
	_, err = store.Get(ctx, key)
	assert.Equal(t, ErrNotFound, err)
}

func TestNewRedisStore(t *testing.T) {
	store := NewRedisStore("localhost:6379", "", 0)
	assert.NotNil(t, store)

	// Test ping if Redis is available
	ctx := context.Background()
	if err := store.Ping(ctx); err == nil {
		// Redis is available, test basic functionality
		defer store.Close()

		key := "ping-test"
		value := []byte("ping-value")

		err = store.Set(ctx, key, value, time.Minute)
		assert.NoError(t, err)

		retrieved, err := store.Get(ctx, key)
		assert.NoError(t, err)
		assert.Equal(t, value, retrieved)

		err = store.Delete(ctx, key)
		assert.NoError(t, err)
	} else {
		// Redis not available, just test that store was created
		store.Close()
	}
}
