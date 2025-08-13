package auth

import (
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// RateLimiter manages rate limiting for tenants
type RateLimiter struct {
	tenants map[string]*TenantLimiter
	mutex   sync.RWMutex
}

// TenantLimiter tracks rate limiting state for a single tenant
type TenantLimiter struct {
	config            RateLimitConfig
	requestTokens     *TokenBucket
	concurrentStreams *ConcurrentCounter
	lastReset         time.Time
	mutex             sync.RWMutex
}

// TokenBucket implements a token bucket rate limiter
type TokenBucket struct {
	capacity   int
	tokens     int
	refillRate int // tokens per minute
	lastRefill time.Time
	mutex      sync.Mutex
}

// ConcurrentCounter tracks concurrent operations with a limit
type ConcurrentCounter struct {
	current int
	limit   int
	mutex   sync.Mutex
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		tenants: make(map[string]*TenantLimiter),
	}
}

// CheckRequest checks if a request is allowed for the given tenant
func (rl *RateLimiter) CheckRequest(tenantID string, config RateLimitConfig) error {
	rl.mutex.Lock()
	limiter, exists := rl.tenants[tenantID]
	if !exists {
		limiter = NewTenantLimiter(config)
		rl.tenants[tenantID] = limiter
	}
	rl.mutex.Unlock()

	return limiter.CheckRequest()
}

// CheckStream checks if a new stream is allowed for the given tenant
func (rl *RateLimiter) CheckStream(tenantID string, config RateLimitConfig) error {
	rl.mutex.Lock()
	limiter, exists := rl.tenants[tenantID]
	if !exists {
		limiter = NewTenantLimiter(config)
		rl.tenants[tenantID] = limiter
	}
	rl.mutex.Unlock()

	return limiter.CheckStream()
}

// ReleaseStream releases a stream slot for the given tenant
func (rl *RateLimiter) ReleaseStream(tenantID string) {
	rl.mutex.RLock()
	limiter, exists := rl.tenants[tenantID]
	rl.mutex.RUnlock()

	if exists {
		limiter.ReleaseStream()
	}
}

// GetStats returns rate limiting statistics for a tenant
func (rl *RateLimiter) GetStats(tenantID string) map[string]interface{} {
	rl.mutex.RLock()
	limiter, exists := rl.tenants[tenantID]
	rl.mutex.RUnlock()

	if !exists {
		return map[string]interface{}{
			"tenant_id": tenantID,
			"exists":    false,
		}
	}

	return limiter.GetStats()
}

// NewTenantLimiter creates a new tenant limiter
func NewTenantLimiter(config RateLimitConfig) *TenantLimiter {
	now := time.Now()

	return &TenantLimiter{
		config: config,
		requestTokens: &TokenBucket{
			capacity:   config.BurstSize,
			tokens:     config.BurstSize,
			refillRate: config.RequestsPerMinute,
			lastRefill: now,
		},
		concurrentStreams: &ConcurrentCounter{
			current: 0,
			limit:   config.ConcurrentStreams,
		},
		lastReset: now,
	}
}

// CheckRequest checks if a request is allowed
func (tl *TenantLimiter) CheckRequest() error {
	tl.mutex.Lock()
	defer tl.mutex.Unlock()

	if !tl.requestTokens.TryConsume(1) {
		// Calculate retry after time
		retryAfter := tl.requestTokens.TimeToRefill(1)
		return &types.APIError{
			Code:    types.ErrRateLimited,
			Message: "Request rate limit exceeded",
			Data: types.ErrorData{
				RetryAfterMS: int(retryAfter.Milliseconds()),
				Details: map[string]interface{}{
					"limit":  tl.config.RequestsPerMinute,
					"window": "1m",
				},
			},
			Temporary: true,
		}
	}

	return nil
}

// CheckStream checks if a new stream is allowed
func (tl *TenantLimiter) CheckStream() error {
	tl.mutex.Lock()
	defer tl.mutex.Unlock()

	if !tl.concurrentStreams.TryAcquire() {
		return &types.APIError{
			Code:    types.ErrRateLimited,
			Message: "Concurrent stream limit exceeded",
			Data: types.ErrorData{
				RetryAfterMS: 1000, // Suggest retry after 1 second
				Details: map[string]interface{}{
					"current_streams": tl.concurrentStreams.current,
					"limit":           tl.concurrentStreams.limit,
				},
			},
			Temporary: true,
		}
	}

	return nil
}

// ReleaseStream releases a stream slot
func (tl *TenantLimiter) ReleaseStream() {
	tl.mutex.Lock()
	defer tl.mutex.Unlock()

	tl.concurrentStreams.Release()
}

// GetStats returns statistics for this tenant limiter
func (tl *TenantLimiter) GetStats() map[string]interface{} {
	tl.mutex.RLock()
	defer tl.mutex.RUnlock()

	return map[string]interface{}{
		"requests_per_minute": tl.config.RequestsPerMinute,
		"burst_size":          tl.config.BurstSize,
		"concurrent_streams":  tl.config.ConcurrentStreams,
		"current_tokens":      tl.requestTokens.tokens,
		"current_streams":     tl.concurrentStreams.current,
		"last_reset":          tl.lastReset,
	}
}

// TryConsume attempts to consume tokens from the bucket
func (tb *TokenBucket) TryConsume(tokens int) bool {
	tb.mutex.Lock()
	defer tb.mutex.Unlock()

	tb.refill()

	if tb.tokens >= tokens {
		tb.tokens -= tokens
		return true
	}

	return false
}

// TimeToRefill calculates time until enough tokens are available
func (tb *TokenBucket) TimeToRefill(tokens int) time.Duration {
	tb.mutex.Lock()
	defer tb.mutex.Unlock()

	tb.refill()

	if tb.tokens >= tokens {
		return 0
	}

	needed := tokens - tb.tokens
	tokensPerSecond := float64(tb.refillRate) / 60.0
	secondsNeeded := float64(needed) / tokensPerSecond

	return time.Duration(secondsNeeded * float64(time.Second))
}

// refill adds tokens to the bucket based on elapsed time
func (tb *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill)

	if elapsed <= 0 {
		return
	}

	// Calculate tokens to add based on elapsed time
	tokensToAdd := int(elapsed.Minutes() * float64(tb.refillRate))

	if tokensToAdd > 0 {
		tb.tokens += tokensToAdd
		if tb.tokens > tb.capacity {
			tb.tokens = tb.capacity
		}
		tb.lastRefill = now
	}
}

// TryAcquire attempts to acquire a slot
func (cc *ConcurrentCounter) TryAcquire() bool {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	if cc.current < cc.limit {
		cc.current++
		return true
	}

	return false
}

// Release releases a slot
func (cc *ConcurrentCounter) Release() {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	if cc.current > 0 {
		cc.current--
	}
}

// Current returns the current count
func (cc *ConcurrentCounter) Current() int {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	return cc.current
}

// Available returns the number of available slots
func (cc *ConcurrentCounter) Available() int {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	return cc.limit - cc.current
}
