package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter()

	config := RateLimitConfig{
		RequestsPerMinute: 60, // 1 per second
		ConcurrentStreams: 2,
		BurstSize:         10,
	}

	tenantID := "test-tenant"

	t.Run("allows requests within limit", func(t *testing.T) {
		// Should allow initial requests up to burst size
		for i := 0; i < config.BurstSize; i++ {
			err := rl.CheckRequest(tenantID, config)
			assert.NoError(t, err, "Request %d should be allowed", i+1)
		}
	})

	t.Run("blocks requests over limit", func(t *testing.T) {
		// Reset by creating new rate limiter
		rl = NewRateLimiter()

		// Consume all burst tokens
		for i := 0; i < config.BurstSize; i++ {
			err := rl.CheckRequest(tenantID, config)
			require.NoError(t, err)
		}

		// Next request should be blocked
		err := rl.CheckRequest(tenantID, config)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Request rate limit exceeded")
	})

	t.Run("allows concurrent streams within limit", func(t *testing.T) {
		rl = NewRateLimiter()

		// Should allow streams up to limit
		for i := 0; i < config.ConcurrentStreams; i++ {
			err := rl.CheckStream(tenantID, config)
			assert.NoError(t, err, "Stream %d should be allowed", i+1)
		}
	})

	t.Run("blocks concurrent streams over limit", func(t *testing.T) {
		rl = NewRateLimiter()

		// Consume all stream slots
		for i := 0; i < config.ConcurrentStreams; i++ {
			err := rl.CheckStream(tenantID, config)
			require.NoError(t, err)
		}

		// Next stream should be blocked
		err := rl.CheckStream(tenantID, config)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Concurrent stream limit exceeded")
	})

	t.Run("releases stream slots", func(t *testing.T) {
		rl = NewRateLimiter()

		// Consume all stream slots
		for i := 0; i < config.ConcurrentStreams; i++ {
			err := rl.CheckStream(tenantID, config)
			require.NoError(t, err)
		}

		// Release one slot
		rl.ReleaseStream(tenantID)

		// Should now allow one more stream
		err := rl.CheckStream(tenantID, config)
		assert.NoError(t, err)
	})

	t.Run("provides stats", func(t *testing.T) {
		rl = NewRateLimiter()

		// Make some requests
		rl.CheckRequest(tenantID, config)
		rl.CheckStream(tenantID, config)

		stats := rl.GetStats(tenantID)
		assert.NotNil(t, stats)
		assert.Contains(t, stats, "requests_per_minute")
		assert.Contains(t, stats, "concurrent_streams")
		assert.Contains(t, stats, "current_streams")
	})
}

func TestTokenBucket(t *testing.T) {
	t.Run("allows consumption within capacity", func(t *testing.T) {
		tb := &TokenBucket{
			capacity:   10,
			tokens:     10,
			refillRate: 60, // 1 per second
			lastRefill: time.Now(),
		}

		// Should allow consumption up to capacity
		for i := 0; i < 10; i++ {
			success := tb.TryConsume(1)
			assert.True(t, success, "Should consume token %d", i+1)
		}

		// Should not allow more
		success := tb.TryConsume(1)
		assert.False(t, success, "Should not consume when empty")
	})

	t.Run("refills tokens over time", func(t *testing.T) {
		tb := &TokenBucket{
			capacity:   10,
			tokens:     0,
			refillRate: 2,                                // 2 per minute
			lastRefill: time.Now().Add(-2 * time.Minute), // 2 minutes ago
		}

		// Should refill 4 tokens (2 minutes * 2 tokens per minute)
		success := tb.TryConsume(1)
		assert.True(t, success, "Should have refilled tokens")

		success = tb.TryConsume(1)
		assert.True(t, success, "Should have second refilled token")

		success = tb.TryConsume(1)
		assert.True(t, success, "Should have third refilled token")

		success = tb.TryConsume(1)
		assert.True(t, success, "Should have fourth refilled token")

		success = tb.TryConsume(1)
		assert.False(t, success, "Should not have fifth token")
	})

	t.Run("calculates time to refill", func(t *testing.T) {
		tb := &TokenBucket{
			capacity:   10,
			tokens:     0,
			refillRate: 60, // 1 per second
			lastRefill: time.Now(),
		}

		timeToRefill := tb.TimeToRefill(1)
		assert.True(t, timeToRefill > 0, "Should need time to refill")
		assert.True(t, timeToRefill <= time.Minute, "Should refill within a minute")
	})
}

func TestConcurrentCounter(t *testing.T) {
	t.Run("allows acquisition within limit", func(t *testing.T) {
		cc := &ConcurrentCounter{
			current: 0,
			limit:   5,
		}

		// Should allow acquisition up to limit
		for i := 0; i < 5; i++ {
			success := cc.TryAcquire()
			assert.True(t, success, "Should acquire slot %d", i+1)
		}

		// Should not allow more
		success := cc.TryAcquire()
		assert.False(t, success, "Should not acquire when at limit")
	})

	t.Run("releases slots correctly", func(t *testing.T) {
		cc := &ConcurrentCounter{
			current: 5,
			limit:   5,
		}

		// Should not allow acquisition when at limit
		success := cc.TryAcquire()
		assert.False(t, success)

		// Release one slot
		cc.Release()

		// Should now allow acquisition
		success = cc.TryAcquire()
		assert.True(t, success)
	})

	t.Run("tracks current and available correctly", func(t *testing.T) {
		cc := &ConcurrentCounter{
			current: 3,
			limit:   10,
		}

		assert.Equal(t, 3, cc.Current())
		assert.Equal(t, 7, cc.Available())
	})
}

func TestDefaultConfigs(t *testing.T) {
	t.Run("default rate limit config", func(t *testing.T) {
		config := DefaultRateLimitConfig()

		assert.Equal(t, 1000, config.RequestsPerMinute)
		assert.Equal(t, 200, config.ConcurrentStreams)
		assert.Equal(t, 100, config.BurstSize)
	})

	t.Run("default quota config", func(t *testing.T) {
		config := DefaultQuotaConfig()

		assert.Equal(t, 100000, config.MaxRequests)
		assert.Equal(t, 10000000, config.MaxTokens)
		assert.Equal(t, 1000.0, config.MaxCostUSD)
		assert.Equal(t, 0, config.ResetHour)
	})

	t.Run("default tenant config", func(t *testing.T) {
		tenantID := "test-tenant"
		config := DefaultTenantConfig(tenantID)

		assert.Equal(t, tenantID, config.ID)
		assert.Equal(t, tenantID, config.Name)
		assert.True(t, config.Enabled)
		assert.NotNil(t, config.APIKeys)
		assert.NotZero(t, config.CreatedAt)
		assert.NotZero(t, config.UpdatedAt)
	})
}
