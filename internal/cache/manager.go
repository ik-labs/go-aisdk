package cache

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
	"golang.org/x/sync/singleflight"
)

// Manager handles caching with in-flight deduplication
type Manager struct {
	store      CacheStore
	hasher     *RequestHasher
	inflight   *singleflight.Group
	config     CacheConfig
	metrics    *CacheMetrics
	metricsMux sync.RWMutex
}

// NewManager creates a new cache manager
func NewManager(store CacheStore, config CacheConfig) *Manager {
	return &Manager{
		store:    store,
		hasher:   &RequestHasher{},
		inflight: &singleflight.Group{},
		config:   config,
		metrics: &CacheMetrics{
			LastUpdated: time.Now(),
		},
	}
}

// Get retrieves a cached response or executes the provided function
func (m *Manager) Get(ctx context.Context, req CacheableRequest, fn func() (*types.ChatResponse, error)) (*types.ChatResponse, error) {
	if !m.config.Enabled {
		return fn()
	}

	// Generate cache key
	key, err := m.hasher.Hash(req)
	if err != nil {
		return fn()
	}

	// Check key size limit
	if len(key) > m.config.MaxKeySize {
		atomic.AddInt64(&m.metrics.Errors, 1)
		return fn()
	}

	// Use singleflight to deduplicate in-flight requests
	result, err, _ := m.inflight.Do(key, func() (interface{}, error) {
		return m.getOrExecute(ctx, key, fn)
	})

	if err != nil {
		return nil, err
	}

	return result.(*types.ChatResponse), nil
}

// getOrExecute attempts to get from cache or executes the function
func (m *Manager) getOrExecute(ctx context.Context, key string, fn func() (*types.ChatResponse, error)) (*types.ChatResponse, error) {
	// Try to get from cache first
	cached, err := m.getFromCache(ctx, key)
	if err == nil && cached != nil {
		atomic.AddInt64(&m.metrics.Hits, 1)
		m.updateHitRatio()
		return cached.Response, nil
	}

	// Cache miss - execute function
	atomic.AddInt64(&m.metrics.Misses, 1)
	m.updateHitRatio()

	response, err := fn()
	if err != nil {
		return nil, err
	}

	// Store in cache (synchronous for consistency)
	m.setInCache(context.Background(), key, response)

	return response, nil
}

// getFromCache retrieves and validates a cached response
func (m *Manager) getFromCache(ctx context.Context, key string) (*CachedResponse, error) {
	data, err := m.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}

	var cached CachedResponse
	if err := json.Unmarshal(data, &cached); err != nil {
		// Invalid cached data - delete it
		go m.store.Delete(context.Background(), key)
		return nil, &CacheError{Op: "unmarshal", Err: err}
	}

	// Check if expired
	if time.Now().After(cached.ExpiresAt) {
		go m.store.Delete(context.Background(), key)
		return nil, ErrNotFound
	}

	return &cached, nil
}

// setInCache stores a response in the cache
func (m *Manager) setInCache(ctx context.Context, key string, response *types.ChatResponse) {
	cached := CachedResponse{
		Response:  response,
		CachedAt:  time.Now(),
		ExpiresAt: time.Now().Add(m.config.DefaultTTL),
	}

	data, err := json.Marshal(cached)
	if err != nil {
		atomic.AddInt64(&m.metrics.Errors, 1)
		return
	}

	// Check value size limit
	if len(data) > m.config.MaxValueSize {
		atomic.AddInt64(&m.metrics.Errors, 1)
		return
	}

	if err := m.store.Set(ctx, key, data, m.config.DefaultTTL); err != nil {
		atomic.AddInt64(&m.metrics.Errors, 1)
	}
}

// Delete removes a specific cache entry
func (m *Manager) Delete(ctx context.Context, req CacheableRequest) error {
	if !m.config.Enabled {
		return ErrCacheDisabled
	}

	key, err := m.hasher.Hash(req)
	if err != nil {
		return err
	}

	return m.store.Delete(ctx, key)
}

// Clear removes all cache entries (if supported by store)
func (m *Manager) Clear(ctx context.Context) error {
	if !m.config.Enabled {
		return ErrCacheDisabled
	}

	// For stores that support it, we could implement a Clear method
	// For now, this is a no-op as it's not required for the MVP
	return nil
}

// GetMetrics returns current cache metrics
func (m *Manager) GetMetrics() CacheMetrics {
	m.metricsMux.RLock()
	defer m.metricsMux.RUnlock()

	return *m.metrics
}

// updateHitRatio calculates and updates the cache hit ratio
func (m *Manager) updateHitRatio() {
	m.metricsMux.Lock()
	defer m.metricsMux.Unlock()

	total := m.metrics.Hits + m.metrics.Misses
	if total > 0 {
		m.metrics.HitRatio = float64(m.metrics.Hits) / float64(total)
	}
	m.metrics.LastUpdated = time.Now()
}

// Close shuts down the cache manager
func (m *Manager) Close() error {
	return m.store.Close()
}

// IsStreamingRequest checks if a request is for streaming (not cacheable)
func IsStreamingRequest(req *types.ChatRequest) bool {
	return req.Stream
}

// ToCacheableRequest converts a ChatRequest to a CacheableRequest
func ToCacheableRequest(req *types.ChatRequest, provider, tenantID, policyVersion, policyDigest string, capabilityFlags map[string]bool) CacheableRequest {
	hasher := &RequestHasher{}
	toolsHash := hasher.HashToolSchemas(req.Tools)

	return CacheableRequest{
		Provider:        provider,
		Model:           req.Model,
		Messages:        req.Messages,
		MaxTokens:       req.MaxTokens,
		Temperature:     req.Temperature,
		TopP:            req.TopP,
		ResponseFormat:  req.ResponseFormat,
		JSONMode:        req.JSONMode,
		ToolSchemasHash: toolsHash,
		PolicyVersion:   policyVersion,
		PolicyDigest:    policyDigest,
		CapabilityFlags: capabilityFlags,
		TenantID:        tenantID,
	}
}

// DefaultConfig returns a default cache configuration
func DefaultConfig() CacheConfig {
	return CacheConfig{
		DefaultTTL:   time.Hour,
		MaxKeySize:   1024,        // 1KB
		MaxValueSize: 1024 * 1024, // 1MB
		Enabled:      true,
	}
}
