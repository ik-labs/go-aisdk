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
	store         CacheStore
	hasher        *RequestHasher
	inflight      *singleflight.Group
	config        CacheConfig
	metrics       *CacheMetrics
	metricsMux    sync.RWMutex
	monitor       *PerformanceMonitor
	optOutChecker *OptOutChecker
}

// NewManager creates a new cache manager
func NewManager(store CacheStore, config CacheConfig) *Manager {
	monitor := NewPerformanceMonitor(config.Enabled)
	return &Manager{
		store:         store,
		hasher:        &RequestHasher{},
		inflight:      &singleflight.Group{},
		config:        config,
		metrics:       &CacheMetrics{LastUpdated: time.Now()},
		monitor:       monitor,
		optOutChecker: NewOptOutChecker(monitor),
	}
}

// NewManagerWithMonitoring creates a new cache manager with custom monitoring
func NewManagerWithMonitoring(store CacheStore, config CacheConfig, monitor *PerformanceMonitor) *Manager {
	return &Manager{
		store:         store,
		hasher:        &RequestHasher{},
		inflight:      &singleflight.Group{},
		config:        config,
		metrics:       &CacheMetrics{LastUpdated: time.Now()},
		monitor:       monitor,
		optOutChecker: NewOptOutChecker(monitor),
	}
}

// Get retrieves a cached response or executes the provided function
func (m *Manager) Get(ctx context.Context, req CacheableRequest, fn func() (*types.ChatResponse, error)) (*types.ChatResponse, error) {
	return m.GetWithOptOut(ctx, req, fn, nil)
}

// GetWithOptOut retrieves a cached response with explicit opt-out support
func (m *Manager) GetWithOptOut(ctx context.Context, req CacheableRequest, fn func() (*types.ChatResponse, error), optOut *CacheOptOut) (*types.ChatResponse, error) {
	if !m.config.Enabled {
		return fn()
	}

	// Check for opt-out conditions
	if shouldOptOut, _ := m.optOutChecker.ShouldOptOut(ctx, req, optOut); shouldOptOut {
		if m.monitor.IsEnabled() {
			m.monitor.RecordOptOut()
		}
		return fn()
	}

	// Generate cache key
	key, err := m.hasher.Hash(req)
	if err != nil {
		if m.monitor.IsEnabled() {
			m.monitor.RecordError()
		}
		return fn()
	}

	// Check key size limit
	if len(key) > m.config.MaxKeySize {
		atomic.AddInt64(&m.metrics.Errors, 1)
		if m.monitor.IsEnabled() {
			m.monitor.RecordError()
		}
		return fn()
	}

	// Use singleflight to deduplicate in-flight requests
	result, err, _ := m.inflight.Do(key, func() (interface{}, error) {
		return m.getOrExecute(ctx, key, req, fn)
	})

	if err != nil {
		return nil, err
	}

	return result.(*types.ChatResponse), nil
}

// getOrExecute attempts to get from cache or executes the function
func (m *Manager) getOrExecute(ctx context.Context, key string, req CacheableRequest, fn func() (*types.ChatResponse, error)) (*types.ChatResponse, error) {
	// Try to get from cache first
	start := time.Now()
	cached, err := m.getFromCache(ctx, key)
	getLatency := time.Since(start)

	if err == nil && cached != nil {
		// Cache hit
		atomic.AddInt64(&m.metrics.Hits, 1)
		m.updateHitRatio()

		if m.monitor.IsEnabled() {
			// Estimate sizes for monitoring
			keySize := len(key)
			valueSize := m.estimateResponseSize(cached.Response)
			m.monitor.RecordHit(getLatency, keySize, valueSize)
		}

		return cached.Response, nil
	}

	// Cache miss - execute function
	atomic.AddInt64(&m.metrics.Misses, 1)
	m.updateHitRatio()

	if m.monitor.IsEnabled() {
		keySize := len(key)
		m.monitor.RecordMiss(getLatency, keySize)
	}

	response, err := fn()
	if err != nil {
		return nil, err
	}

	// Store in cache (synchronous for consistency)
	setStart := time.Now()
	m.setInCache(context.Background(), key, response)
	setLatency := time.Since(setStart)

	if m.monitor.IsEnabled() {
		keySize := len(key)
		valueSize := m.estimateResponseSize(response)
		m.monitor.RecordSet(setLatency, keySize, valueSize)
	}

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

// GetPerformanceMetrics returns detailed performance metrics
func (m *Manager) GetPerformanceMetrics() DetailedMetrics {
	if m.monitor == nil {
		return DetailedMetrics{}
	}
	return m.monitor.GetMetrics()
}

// GetOptOutChecker returns the opt-out checker for configuration
func (m *Manager) GetOptOutChecker() *OptOutChecker {
	return m.optOutChecker
}

// SetMonitoringEnabled enables or disables performance monitoring
func (m *Manager) SetMonitoringEnabled(enabled bool) {
	if m.monitor != nil {
		m.monitor.SetEnabled(enabled)
	}
}

// IsMonitoringEnabled returns whether performance monitoring is enabled
func (m *Manager) IsMonitoringEnabled() bool {
	if m.monitor == nil {
		return false
	}
	return m.monitor.IsEnabled()
}

// ResetMetrics clears all performance metrics
func (m *Manager) ResetMetrics() {
	if m.monitor != nil {
		m.monitor.Reset()
	}

	m.metricsMux.Lock()
	defer m.metricsMux.Unlock()
	m.metrics = &CacheMetrics{LastUpdated: time.Now()}
}

// estimateResponseSize estimates the size of a response for monitoring
func (m *Manager) estimateResponseSize(response *types.ChatResponse) int {
	if response == nil {
		return 0
	}

	size := 0

	// Estimate based on string fields
	size += len(response.ID)
	size += len(response.Model)

	// Estimate message content size
	for _, msg := range response.Messages {
		size += len(string(msg.Role))
		for _, content := range msg.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					size += len(text)
				}
			}
		}
	}

	// Add some overhead for JSON structure and other fields
	size += 200

	return size
}
