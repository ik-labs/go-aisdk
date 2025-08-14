package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrometheusCollector_RecordRequest(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record a request
	rm := collector.RecordRequest("openai", "gpt-4", "route1", "tenant1")

	// Verify request metrics
	assert.Equal(t, "openai", rm.Provider)
	assert.Equal(t, "gpt-4", rm.Model)
	assert.Equal(t, "route1", rm.Route)
	assert.Equal(t, "tenant1", rm.Tenant)
	assert.WithinDuration(t, time.Now(), rm.StartTime, time.Second)

	// Check that counter was incremented
	expected := `
		# HELP llm_requests_total Total number of LLM requests
		# TYPE llm_requests_total counter
		llm_requests_total{model="gpt-4",provider="openai",route="route1",tenant="tenant1"} 1
	`
	err := testutil.CollectAndCompare(collector.requestsTotal, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestPrometheusCollector_RecordError(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record an error
	collector.RecordError("rate_limited", "openai", "gpt-4", "tenant1")

	// Check that error counter was incremented
	expected := `
		# HELP llm_errors_total Total number of LLM errors
		# TYPE llm_errors_total counter
		llm_errors_total{code="rate_limited",model="gpt-4",provider="openai",tenant="tenant1"} 1
	`
	err := testutil.CollectAndCompare(collector.errorsTotal, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestPrometheusCollector_RecordLatency(t *testing.T) {
	collector := NewPrometheusCollector()

	// Create request metrics with past start time
	rm := &RequestMetrics{
		Provider:  "openai",
		Model:     "gpt-4",
		Route:     "route1",
		Tenant:    "tenant1",
		StartTime: time.Now().Add(-500 * time.Millisecond),
	}

	// Record latency
	collector.RecordLatency(rm)

	// Get the metric family
	metricFamily, err := collector.registry.Gather()
	require.NoError(t, err)

	// Find our histogram
	var found bool
	for _, mf := range metricFamily {
		if mf.GetName() == "llm_latency_seconds" {
			found = true
			assert.Len(t, mf.GetMetric(), 1)

			histogram := mf.GetMetric()[0].GetHistogram()
			assert.Equal(t, uint64(1), histogram.GetSampleCount())
			assert.True(t, histogram.GetSampleSum() > 0.4) // Should be around 0.5 seconds
		}
	}
	assert.True(t, found, "Histogram metric not found")
}

func TestPrometheusCollector_RecordTokens(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record tokens
	collector.RecordTokens("prompt", "openai", "gpt-4", "tenant1", 100)
	collector.RecordTokens("completion", "openai", "gpt-4", "tenant1", 50)

	// Check that token counters were incremented
	expected := `
		# HELP llm_tokens_total Total number of tokens processed
		# TYPE llm_tokens_total counter
		llm_tokens_total{model="gpt-4",provider="openai",role="completion",tenant="tenant1"} 50
		llm_tokens_total{model="gpt-4",provider="openai",role="prompt",tenant="tenant1"} 100
	`
	err := testutil.CollectAndCompare(collector.tokensTotal, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestPrometheusCollector_RecordCost(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record costs
	collector.RecordCost("openai", "gpt-4", "tenant1", 0.002, true)
	collector.RecordCost("openai", "gpt-4", "tenant1", 0.0018, false)

	// Check that cost counters were incremented
	expected := `
		# HELP llm_cost_usd Total cost in USD
		# TYPE llm_cost_usd counter
		llm_cost_usd{estimated="false",model="gpt-4",provider="openai",tenant="tenant1"} 0.0018
		llm_cost_usd{estimated="true",model="gpt-4",provider="openai",tenant="tenant1"} 0.002
	`
	err := testutil.CollectAndCompare(collector.costUSD, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestPrometheusCollector_CacheMetrics(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record cache hits and misses
	collector.RecordCacheHit("tenant1")
	collector.RecordCacheHit("tenant1")
	collector.RecordCacheMiss("tenant1")

	// Check cache hit metrics
	expectedHits := `
		# HELP llm_cache_hits_total Total number of cache hits
		# TYPE llm_cache_hits_total counter
		llm_cache_hits_total{tenant="tenant1"} 2
	`
	err := testutil.CollectAndCompare(collector.cacheHitsTotal, strings.NewReader(expectedHits))
	assert.NoError(t, err)

	// Check cache miss metrics
	expectedMisses := `
		# HELP llm_cache_misses_total Total number of cache misses
		# TYPE llm_cache_misses_total counter
		llm_cache_misses_total{tenant="tenant1"} 1
	`
	err = testutil.CollectAndCompare(collector.cacheMissesTotal, strings.NewReader(expectedMisses))
	assert.NoError(t, err)
}

func TestPrometheusCollector_OperationalMetrics(t *testing.T) {
	collector := NewPrometheusCollector()

	// Set operational metrics
	collector.SetActiveStreams("tenant1", 5)
	collector.SetQueueDepth("processing", 10)

	// Check active streams gauge
	expectedStreams := `
		# HELP llm_active_streams Number of active streaming connections
		# TYPE llm_active_streams gauge
		llm_active_streams{tenant="tenant1"} 5
	`
	err := testutil.CollectAndCompare(collector.activeStreams, strings.NewReader(expectedStreams))
	assert.NoError(t, err)

	// Check queue depth gauge
	expectedQueue := `
		# HELP llm_queue_depth Current queue depth for processing requests
		# TYPE llm_queue_depth gauge
		llm_queue_depth{queue_type="processing"} 10
	`
	err = testutil.CollectAndCompare(collector.queueDepth, strings.NewReader(expectedQueue))
	assert.NoError(t, err)
}

func TestMetricsMiddleware(t *testing.T) {
	collector := NewPrometheusCollector()
	middleware := NewMetricsMiddleware(collector)

	// Create a test handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond) // Simulate processing time
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Wrap with middleware
	wrappedHandler := middleware.Middleware(handler)

	// Create test request
	req := httptest.NewRequest("POST", "/v1/chat", nil)
	req.Header.Set("X-Tenant-ID", "test-tenant")

	recorder := httptest.NewRecorder()

	// Execute request
	wrappedHandler.ServeHTTP(recorder, req)

	// Verify response
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "OK", recorder.Body.String())

	// Verify metrics were recorded
	metricFamilies, err := collector.registry.Gather()
	require.NoError(t, err)

	// Check that request was recorded
	var requestsFound bool
	for _, mf := range metricFamilies {
		if mf.GetName() == "llm_requests_total" {
			requestsFound = true
			assert.Len(t, mf.GetMetric(), 1)

			metric := mf.GetMetric()[0]
			assert.Equal(t, float64(1), metric.GetCounter().GetValue())

			// Check labels
			labels := make(map[string]string)
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			assert.Equal(t, "test-tenant", labels["tenant"])
			assert.Equal(t, "gateway", labels["provider"])
		}
	}
	assert.True(t, requestsFound, "Request metrics not found")
}

func TestMetricsMiddleware_ErrorHandling(t *testing.T) {
	collector := NewPrometheusCollector()
	middleware := NewMetricsMiddleware(collector)

	// Create a test handler that returns an error
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("Bad Request"))
	})

	// Wrap with middleware
	wrappedHandler := middleware.Middleware(handler)

	// Create test request
	req := httptest.NewRequest("POST", "/v1/chat", nil)
	recorder := httptest.NewRecorder()

	// Execute request
	wrappedHandler.ServeHTTP(recorder, req)

	// Verify error was recorded
	expected := `
		# HELP llm_errors_total Total number of LLM errors
		# TYPE llm_errors_total counter
		llm_errors_total{code="invalid_params",model="http",provider="gateway",tenant="default"} 1
	`
	err := testutil.CollectAndCompare(collector.errorsTotal, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestStreamMetricsTracker(t *testing.T) {
	collector := NewPrometheusCollector()
	tracker := NewStreamMetricsTracker(collector)

	// Start streams
	tracker.StartStream("tenant1")
	tracker.StartStream("tenant1")
	tracker.StartStream("tenant2")

	// Check active streams
	assert.Equal(t, 2, tracker.GetActiveStreams("tenant1"))
	assert.Equal(t, 1, tracker.GetActiveStreams("tenant2"))

	// End a stream
	tracker.EndStream("tenant1")
	assert.Equal(t, 1, tracker.GetActiveStreams("tenant1"))

	// Verify metrics
	expected := `
		# HELP llm_active_streams Number of active streaming connections
		# TYPE llm_active_streams gauge
		llm_active_streams{tenant="tenant1"} 1
		llm_active_streams{tenant="tenant2"} 1
	`
	err := testutil.CollectAndCompare(collector.activeStreams, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestQueueMetricsTracker(t *testing.T) {
	collector := NewPrometheusCollector()
	tracker := NewQueueMetricsTracker(collector)

	// Set and modify queue depths
	tracker.SetDepth("processing", 5)
	tracker.IncrementDepth("processing")
	tracker.IncrementDepth("streaming")
	tracker.DecrementDepth("processing")

	// Check depths
	assert.Equal(t, 5, tracker.GetDepth("processing"))
	assert.Equal(t, 1, tracker.GetDepth("streaming"))

	// Verify metrics
	expected := `
		# HELP llm_queue_depth Current queue depth for processing requests
		# TYPE llm_queue_depth gauge
		llm_queue_depth{queue_type="processing"} 5
		llm_queue_depth{queue_type="streaming"} 1
	`
	err := testutil.CollectAndCompare(collector.queueDepth, strings.NewReader(expected))
	assert.NoError(t, err)
}

func TestMetricsServer(t *testing.T) {
	collector := NewPrometheusCollector()

	// Record some test metrics
	collector.RecordRequest("openai", "gpt-4", "route1", "tenant1")
	collector.RecordCost("openai", "gpt-4", "tenant1", 0.002, true)

	// Create metrics server
	server := NewMetricsServer(collector, "0") // Use port 0 for testing

	// Test that server can be created
	assert.NotNil(t, server)
	assert.Equal(t, "0", server.Port())

	// Test that handler works
	handler := collector.Handler()
	assert.NotNil(t, handler)

	// Test shutdown without starting (should not error)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := server.Stop(ctx)
	assert.NoError(t, err)
}

func TestGetErrorCodeFromStatus(t *testing.T) {
	tests := []struct {
		status   int
		expected string
	}{
		{400, "invalid_params"},
		{401, "auth_failed"},
		{403, "policy_violation"},
		{408, "timeout"},
		{413, "request_too_large"},
		{429, "rate_limited"},
		{500, "provider_unavailable"},
		{502, "provider_unavailable"},
		{503, "provider_unavailable"},
		{504, "provider_unavailable"},
		{418, "unknown"}, // I'm a teapot
	}

	for _, test := range tests {
		result := getErrorCodeFromStatus(test.status)
		assert.Equal(t, test.expected, result, "Status code %d should map to %s", test.status, test.expected)
	}
}

func TestExtractTenant(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(*http.Request)
		expected string
	}{
		{
			name: "from context",
			setup: func(r *http.Request) {
				ctx := context.WithValue(r.Context(), "tenant_id", "context-tenant")
				*r = *r.WithContext(ctx)
			},
			expected: "context-tenant",
		},
		{
			name: "from header",
			setup: func(r *http.Request) {
				r.Header.Set("X-Tenant-ID", "header-tenant")
			},
			expected: "header-tenant",
		},
		{
			name:     "default",
			setup:    func(r *http.Request) {},
			expected: "default",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/test", nil)
			test.setup(req)

			result := extractTenant(req)
			assert.Equal(t, test.expected, result)
		})
	}
}
