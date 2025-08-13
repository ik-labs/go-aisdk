package cache

import (
	"context"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestPerformanceMonitor_RecordHit(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	latency := 50 * time.Millisecond
	keySize := 100
	valueSize := 500

	monitor.RecordHit(latency, keySize, valueSize)

	metrics := monitor.GetMetrics()
	assert.Equal(t, int64(1), metrics.Hits)
	assert.Equal(t, 50.0, metrics.AvgHitLatency)
	assert.Equal(t, keySize, metrics.KeySizeStats.Min)
	assert.Equal(t, keySize, metrics.KeySizeStats.Max)
	assert.Equal(t, float64(keySize), metrics.KeySizeStats.Avg)
	assert.Equal(t, valueSize, metrics.ValueSizeStats.Min)
	assert.Equal(t, valueSize, metrics.ValueSizeStats.Max)
	assert.Equal(t, float64(valueSize), metrics.ValueSizeStats.Avg)
}

func TestPerformanceMonitor_RecordMiss(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	latency := 25 * time.Millisecond
	keySize := 150

	monitor.RecordMiss(latency, keySize)

	metrics := monitor.GetMetrics()
	assert.Equal(t, int64(1), metrics.Misses)
	assert.Equal(t, 25.0, metrics.AvgMissLatency)
	assert.Equal(t, keySize, metrics.KeySizeStats.Min)
	assert.Equal(t, keySize, metrics.KeySizeStats.Max)
	assert.Equal(t, float64(keySize), metrics.KeySizeStats.Avg)
}

func TestPerformanceMonitor_RecordSet(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	latency := 10 * time.Millisecond
	keySize := 80
	valueSize := 300

	monitor.RecordSet(latency, keySize, valueSize)

	metrics := monitor.GetMetrics()
	assert.Equal(t, 10.0, metrics.AvgSetLatency)
}

func TestPerformanceMonitor_Ratios(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	// Record various events
	monitor.RecordHit(10*time.Millisecond, 100, 500)
	monitor.RecordHit(15*time.Millisecond, 120, 600)
	monitor.RecordMiss(20*time.Millisecond, 110)
	monitor.RecordError()
	monitor.RecordOptOut()

	metrics := monitor.GetMetrics()

	// Total events: 2 hits + 1 miss + 1 error + 1 opt-out = 5
	assert.Equal(t, int64(2), metrics.Hits)
	assert.Equal(t, int64(1), metrics.Misses)
	assert.Equal(t, int64(1), metrics.Errors)
	assert.Equal(t, int64(1), metrics.OptOuts)

	assert.Equal(t, 0.4, metrics.HitRatio)    // 2/5
	assert.Equal(t, 0.2, metrics.ErrorRatio)  // 1/5
	assert.Equal(t, 0.2, metrics.OptOutRatio) // 1/5
}

func TestPerformanceMonitor_SizeStats(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	// Record hits with different sizes
	monitor.RecordHit(10*time.Millisecond, 100, 400)
	monitor.RecordHit(15*time.Millisecond, 200, 600)
	monitor.RecordHit(20*time.Millisecond, 150, 500)

	metrics := monitor.GetMetrics()

	// Key size stats: 100, 200, 150
	assert.Equal(t, 100, metrics.KeySizeStats.Min)
	assert.Equal(t, 200, metrics.KeySizeStats.Max)
	assert.Equal(t, 150.0, metrics.KeySizeStats.Avg) // (100+200+150)/3
	assert.Equal(t, int64(450), metrics.KeySizeStats.Total)
	assert.Equal(t, int64(3), metrics.KeySizeStats.Count)

	// Value size stats: 400, 600, 500
	assert.Equal(t, 400, metrics.ValueSizeStats.Min)
	assert.Equal(t, 600, metrics.ValueSizeStats.Max)
	assert.Equal(t, 500.0, metrics.ValueSizeStats.Avg) // (400+600+500)/3
	assert.Equal(t, int64(1500), metrics.ValueSizeStats.Total)
	assert.Equal(t, int64(3), metrics.ValueSizeStats.Count)
}

func TestPerformanceMonitor_Disabled(t *testing.T) {
	monitor := NewPerformanceMonitor(false)

	// Record events when disabled
	monitor.RecordHit(10*time.Millisecond, 100, 500)
	monitor.RecordMiss(20*time.Millisecond, 110)
	monitor.RecordError()
	monitor.RecordOptOut()

	metrics := monitor.GetMetrics()

	// All metrics should be zero when disabled
	assert.Equal(t, int64(0), metrics.Hits)
	assert.Equal(t, int64(0), metrics.Misses)
	assert.Equal(t, int64(0), metrics.Errors)
	assert.Equal(t, int64(0), metrics.OptOuts)
}

func TestPerformanceMonitor_Reset(t *testing.T) {
	monitor := NewPerformanceMonitor(true)

	// Record some events
	monitor.RecordHit(10*time.Millisecond, 100, 500)
	monitor.RecordMiss(20*time.Millisecond, 110)

	metrics := monitor.GetMetrics()
	assert.Equal(t, int64(1), metrics.Hits)
	assert.Equal(t, int64(1), metrics.Misses)

	// Reset metrics
	monitor.Reset()

	metrics = monitor.GetMetrics()
	assert.Equal(t, int64(0), metrics.Hits)
	assert.Equal(t, int64(0), metrics.Misses)
	assert.Equal(t, 0.0, metrics.HitRatio)
}

func TestOptOutChecker_ExplicitOptOut(t *testing.T) {
	monitor := NewPerformanceMonitor(true)
	checker := NewOptOutChecker(monitor)

	req := CacheableRequest{
		Provider: "openai",
		Model:    "gpt-4",
		TenantID: "test-tenant",
	}

	// No opt-out
	shouldOptOut, reason := checker.ShouldOptOut(context.Background(), req, nil)
	assert.False(t, shouldOptOut)
	assert.Empty(t, reason)

	// Explicit opt-out
	optOut := &CacheOptOut{
		Disabled: true,
		Reason:   "user requested",
	}

	shouldOptOut, reason = checker.ShouldOptOut(context.Background(), req, optOut)
	assert.True(t, shouldOptOut)
	assert.Equal(t, "user requested", reason)

	// Note: opt-out recording is now done by the manager, not the checker
}

func TestOptOutChecker_GlobalOptOut(t *testing.T) {
	monitor := NewPerformanceMonitor(true)
	checker := NewOptOutChecker(monitor)

	req := CacheableRequest{
		Provider: "openai",
		Model:    "gpt-4",
		TenantID: "test-tenant",
	}

	// Enable global opt-out
	checker.SetGlobalOptOut(true)
	assert.True(t, checker.IsGlobalOptOut())

	shouldOptOut, reason := checker.ShouldOptOut(context.Background(), req, nil)
	assert.True(t, shouldOptOut)
	assert.Equal(t, "global opt-out enabled", reason)

	// Disable global opt-out
	checker.SetGlobalOptOut(false)
	assert.False(t, checker.IsGlobalOptOut())

	shouldOptOut, reason = checker.ShouldOptOut(context.Background(), req, nil)
	assert.False(t, shouldOptOut)
	assert.Empty(t, reason)
}

func TestOptOutChecker_Rules(t *testing.T) {
	monitor := NewPerformanceMonitor(true)
	checker := NewOptOutChecker(monitor)

	// Add a rule for high temperature
	rule := HighTemperatureOptOutRule(0.8)
	checker.AddRule(rule)

	// Request with low temperature - should not opt out
	req1 := CacheableRequest{
		Provider:    "openai",
		Model:       "gpt-4",
		Temperature: 0.5,
		TenantID:    "test-tenant",
	}

	shouldOptOut, reason := checker.ShouldOptOut(context.Background(), req1, nil)
	assert.False(t, shouldOptOut)
	assert.Empty(t, reason)

	// Request with high temperature - should opt out
	req2 := CacheableRequest{
		Provider:    "openai",
		Model:       "gpt-4",
		Temperature: 0.9,
		TenantID:    "test-tenant",
	}

	shouldOptOut, reason = checker.ShouldOptOut(context.Background(), req2, nil)
	assert.True(t, shouldOptOut)
	assert.Equal(t, "temperature too high for effective caching", reason)

	// Verify rules can be retrieved
	rules := checker.GetRules()
	assert.Len(t, rules, 1)
	assert.Equal(t, "high_temperature", rules[0].Name)
}

func TestOptOutChecker_RemoveRule(t *testing.T) {
	monitor := NewPerformanceMonitor(true)
	checker := NewOptOutChecker(monitor)

	// Add multiple rules
	rule1 := HighTemperatureOptOutRule(0.8)
	rule2 := LargeRequestOptOutRule(1000)
	checker.AddRule(rule1)
	checker.AddRule(rule2)

	assert.Len(t, checker.GetRules(), 2)

	// Remove one rule
	removed := checker.RemoveRule("high_temperature")
	assert.True(t, removed)
	assert.Len(t, checker.GetRules(), 1)
	assert.Equal(t, "large_request", checker.GetRules()[0].Name)

	// Try to remove non-existent rule
	removed = checker.RemoveRule("non_existent")
	assert.False(t, removed)
	assert.Len(t, checker.GetRules(), 1)
}

func TestLargeRequestOptOutRule(t *testing.T) {
	rule := LargeRequestOptOutRule(100) // 100 character limit

	// Small request
	smallReq := CacheableRequest{
		Messages: []types.Message{{
			Role:    "user",
			Content: []types.Content{{Type: "text", Data: "Hello"}}, // 5 characters
		}},
		TenantID: "test-tenant",
	}

	shouldOptOut := rule.Condition(context.Background(), smallReq)
	assert.False(t, shouldOptOut)

	// Large request
	largeText := make([]byte, 150)
	for i := range largeText {
		largeText[i] = 'A'
	}

	largeReq := CacheableRequest{
		Messages: []types.Message{{
			Role:    "user",
			Content: []types.Content{{Type: "text", Data: string(largeText)}}, // 150 characters
		}},
		TenantID: "test-tenant",
	}

	shouldOptOut = rule.Condition(context.Background(), largeReq)
	assert.True(t, shouldOptOut)
}

func TestTenantOptOutRule(t *testing.T) {
	excludedTenants := []string{"tenant1", "tenant2"}
	rule := TenantOptOutRule(excludedTenants)

	// Allowed tenant
	allowedReq := CacheableRequest{
		TenantID: "tenant3",
	}

	shouldOptOut := rule.Condition(context.Background(), allowedReq)
	assert.False(t, shouldOptOut)

	// Excluded tenant
	excludedReq := CacheableRequest{
		TenantID: "tenant1",
	}

	shouldOptOut = rule.Condition(context.Background(), excludedReq)
	assert.True(t, shouldOptOut)
}
