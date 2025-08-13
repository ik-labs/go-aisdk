package cache

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// PerformanceMonitor tracks detailed cache performance metrics
type PerformanceMonitor struct {
	metrics    *DetailedMetrics
	metricsMux sync.RWMutex
	startTime  time.Time
	enabled    bool
}

// DetailedMetrics provides comprehensive cache performance data
type DetailedMetrics struct {
	// Basic counters
	Hits    int64 `json:"hits"`
	Misses  int64 `json:"misses"`
	Errors  int64 `json:"errors"`
	OptOuts int64 `json:"opt_outs"`

	// Performance metrics
	HitRatio    float64 `json:"hit_ratio"`
	ErrorRatio  float64 `json:"error_ratio"`
	OptOutRatio float64 `json:"opt_out_ratio"`

	// Timing metrics (in milliseconds)
	AvgHitLatency  float64 `json:"avg_hit_latency_ms"`
	AvgMissLatency float64 `json:"avg_miss_latency_ms"`
	AvgSetLatency  float64 `json:"avg_set_latency_ms"`

	// Size metrics
	KeySizeStats   SizeStats `json:"key_size_stats"`
	ValueSizeStats SizeStats `json:"value_size_stats"`

	// Time tracking
	LastUpdated time.Time `json:"last_updated"`
	Uptime      float64   `json:"uptime_seconds"`

	// Internal timing accumulators (not exported)
	totalHitLatency  int64
	totalMissLatency int64
	totalSetLatency  int64
	hitCount         int64
	missCount        int64
	setCount         int64
}

// SizeStats tracks size-related statistics
type SizeStats struct {
	Min   int     `json:"min"`
	Max   int     `json:"max"`
	Avg   float64 `json:"avg"`
	Total int64   `json:"total"`
	Count int64   `json:"count"`
}

// NewPerformanceMonitor creates a new performance monitor
func NewPerformanceMonitor(enabled bool) *PerformanceMonitor {
	return &PerformanceMonitor{
		metrics: &DetailedMetrics{
			LastUpdated: time.Now(),
		},
		startTime: time.Now(),
		enabled:   enabled,
	}
}

// RecordHit records a cache hit with timing information
func (pm *PerformanceMonitor) RecordHit(latency time.Duration, keySize, valueSize int) {
	if !pm.enabled {
		return
	}

	atomic.AddInt64(&pm.metrics.Hits, 1)
	atomic.AddInt64(&pm.metrics.totalHitLatency, latency.Nanoseconds()/1000000) // Convert to ms
	atomic.AddInt64(&pm.metrics.hitCount, 1)

	pm.updateSizeStats(&pm.metrics.KeySizeStats, keySize)
	pm.updateSizeStats(&pm.metrics.ValueSizeStats, valueSize)
	pm.updateRatios()
}

// RecordMiss records a cache miss with timing information
func (pm *PerformanceMonitor) RecordMiss(latency time.Duration, keySize int) {
	if !pm.enabled {
		return
	}

	atomic.AddInt64(&pm.metrics.Misses, 1)
	atomic.AddInt64(&pm.metrics.totalMissLatency, latency.Nanoseconds()/1000000) // Convert to ms
	atomic.AddInt64(&pm.metrics.missCount, 1)

	pm.updateSizeStats(&pm.metrics.KeySizeStats, keySize)
	pm.updateRatios()
}

// RecordSet records a cache set operation with timing information
func (pm *PerformanceMonitor) RecordSet(latency time.Duration, keySize, valueSize int) {
	if !pm.enabled {
		return
	}

	atomic.AddInt64(&pm.metrics.totalSetLatency, latency.Nanoseconds()/1000000) // Convert to ms
	atomic.AddInt64(&pm.metrics.setCount, 1)

	pm.updateSizeStats(&pm.metrics.KeySizeStats, keySize)
	pm.updateSizeStats(&pm.metrics.ValueSizeStats, valueSize)
}

// RecordError records a cache error
func (pm *PerformanceMonitor) RecordError() {
	if !pm.enabled {
		return
	}

	atomic.AddInt64(&pm.metrics.Errors, 1)
	pm.updateRatios()
}

// RecordOptOut records a cache opt-out
func (pm *PerformanceMonitor) RecordOptOut() {
	if !pm.enabled {
		return
	}

	atomic.AddInt64(&pm.metrics.OptOuts, 1)
	pm.updateRatios()
}

// GetMetrics returns current detailed metrics
func (pm *PerformanceMonitor) GetMetrics() DetailedMetrics {
	if !pm.enabled {
		return DetailedMetrics{}
	}

	pm.metricsMux.Lock()
	defer pm.metricsMux.Unlock()

	// Update calculated fields
	pm.updateLatencyAverages()
	pm.metrics.Uptime = time.Since(pm.startTime).Seconds()
	pm.metrics.LastUpdated = time.Now()

	// Return a copy
	return *pm.metrics
}

// Reset clears all metrics
func (pm *PerformanceMonitor) Reset() {
	if !pm.enabled {
		return
	}

	pm.metricsMux.Lock()
	defer pm.metricsMux.Unlock()

	pm.metrics = &DetailedMetrics{
		LastUpdated: time.Now(),
	}
	pm.startTime = time.Now()
}

// IsEnabled returns whether monitoring is enabled
func (pm *PerformanceMonitor) IsEnabled() bool {
	return pm.enabled
}

// SetEnabled enables or disables monitoring
func (pm *PerformanceMonitor) SetEnabled(enabled bool) {
	pm.enabled = enabled
	if enabled && pm.metrics.LastUpdated.IsZero() {
		pm.metrics.LastUpdated = time.Now()
		pm.startTime = time.Now()
	}
}

// updateRatios calculates hit, error, and opt-out ratios
func (pm *PerformanceMonitor) updateRatios() {
	pm.metricsMux.Lock()
	defer pm.metricsMux.Unlock()

	total := pm.metrics.Hits + pm.metrics.Misses + pm.metrics.Errors + pm.metrics.OptOuts
	if total > 0 {
		pm.metrics.HitRatio = float64(pm.metrics.Hits) / float64(total)
		pm.metrics.ErrorRatio = float64(pm.metrics.Errors) / float64(total)
		pm.metrics.OptOutRatio = float64(pm.metrics.OptOuts) / float64(total)
	}
}

// updateLatencyAverages calculates average latencies
func (pm *PerformanceMonitor) updateLatencyAverages() {
	if pm.metrics.hitCount > 0 {
		pm.metrics.AvgHitLatency = float64(pm.metrics.totalHitLatency) / float64(pm.metrics.hitCount)
	}
	if pm.metrics.missCount > 0 {
		pm.metrics.AvgMissLatency = float64(pm.metrics.totalMissLatency) / float64(pm.metrics.missCount)
	}
	if pm.metrics.setCount > 0 {
		pm.metrics.AvgSetLatency = float64(pm.metrics.totalSetLatency) / float64(pm.metrics.setCount)
	}
}

// updateSizeStats updates size statistics atomically
func (pm *PerformanceMonitor) updateSizeStats(stats *SizeStats, size int) {
	pm.metricsMux.Lock()
	defer pm.metricsMux.Unlock()

	if stats.Count == 0 || size < stats.Min {
		stats.Min = size
	}
	if size > stats.Max {
		stats.Max = size
	}

	stats.Total += int64(size)
	stats.Count++
	stats.Avg = float64(stats.Total) / float64(stats.Count)
}

// CacheOptOut represents cache opt-out configuration
type CacheOptOut struct {
	// Per-request opt-out
	Disabled bool `json:"disabled"`

	// Reason for opt-out (for monitoring)
	Reason string `json:"reason,omitempty"`

	// Context-specific opt-out
	Context map[string]interface{} `json:"context,omitempty"`
}

// OptOutChecker provides methods to check if caching should be disabled
type OptOutChecker struct {
	globalOptOut bool
	rules        []OptOutRule
	monitor      *PerformanceMonitor
}

// OptOutRule defines a rule for cache opt-out
type OptOutRule struct {
	Name      string                                       `json:"name"`
	Condition func(context.Context, CacheableRequest) bool `json:"-"`
	Reason    string                                       `json:"reason"`
	Enabled   bool                                         `json:"enabled"`
}

// NewOptOutChecker creates a new opt-out checker
func NewOptOutChecker(monitor *PerformanceMonitor) *OptOutChecker {
	return &OptOutChecker{
		monitor: monitor,
		rules:   make([]OptOutRule, 0),
	}
}

// AddRule adds an opt-out rule
func (oc *OptOutChecker) AddRule(rule OptOutRule) {
	oc.rules = append(oc.rules, rule)
}

// ShouldOptOut checks if caching should be disabled for a request
func (oc *OptOutChecker) ShouldOptOut(ctx context.Context, req CacheableRequest, explicitOptOut *CacheOptOut) (bool, string) {
	// Check explicit opt-out first
	if explicitOptOut != nil && explicitOptOut.Disabled {
		return true, explicitOptOut.Reason
	}

	// Check global opt-out
	if oc.globalOptOut {
		return true, "global opt-out enabled"
	}

	// Check rules
	for _, rule := range oc.rules {
		if rule.Enabled && rule.Condition(ctx, req) {
			return true, rule.Reason
		}
	}

	return false, ""
}

// SetGlobalOptOut enables or disables global cache opt-out
func (oc *OptOutChecker) SetGlobalOptOut(optOut bool) {
	oc.globalOptOut = optOut
}

// IsGlobalOptOut returns whether global opt-out is enabled
func (oc *OptOutChecker) IsGlobalOptOut() bool {
	return oc.globalOptOut
}

// GetRules returns all configured opt-out rules
func (oc *OptOutChecker) GetRules() []OptOutRule {
	return oc.rules
}

// RemoveRule removes an opt-out rule by name
func (oc *OptOutChecker) RemoveRule(name string) bool {
	for i, rule := range oc.rules {
		if rule.Name == name {
			oc.rules = append(oc.rules[:i], oc.rules[i+1:]...)
			return true
		}
	}
	return false
}

// Common opt-out rules

// LargeRequestOptOutRule creates a rule to opt-out for large requests
func LargeRequestOptOutRule(maxMessageLength int) OptOutRule {
	return OptOutRule{
		Name:    "large_request",
		Reason:  "request too large for caching",
		Enabled: true,
		Condition: func(ctx context.Context, req CacheableRequest) bool {
			totalLength := 0
			for _, msg := range req.Messages {
				for _, content := range msg.Content {
					if content.Type == "text" {
						if text, ok := content.Data.(string); ok {
							totalLength += len(text)
						}
					}
				}
			}
			return totalLength > maxMessageLength
		},
	}
}

// HighTemperatureOptOutRule creates a rule to opt-out for high temperature requests
func HighTemperatureOptOutRule(maxTemperature float64) OptOutRule {
	return OptOutRule{
		Name:    "high_temperature",
		Reason:  "temperature too high for effective caching",
		Enabled: true,
		Condition: func(ctx context.Context, req CacheableRequest) bool {
			return req.Temperature > maxTemperature
		},
	}
}

// TenantOptOutRule creates a rule to opt-out for specific tenants
func TenantOptOutRule(excludedTenants []string) OptOutRule {
	tenantMap := make(map[string]bool)
	for _, tenant := range excludedTenants {
		tenantMap[tenant] = true
	}

	return OptOutRule{
		Name:    "tenant_exclusion",
		Reason:  "tenant excluded from caching",
		Enabled: true,
		Condition: func(ctx context.Context, req CacheableRequest) bool {
			return tenantMap[req.TenantID]
		},
	}
}
