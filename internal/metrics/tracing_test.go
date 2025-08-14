package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

func TestDefaultTracingConfig(t *testing.T) {
	config := DefaultTracingConfig()

	assert.Equal(t, ServiceName, config.ServiceName)
	assert.Equal(t, "1.0.0", config.ServiceVersion)
	assert.Equal(t, "development", config.Environment)
	assert.Equal(t, 1.0, config.SampleRate)
	assert.True(t, config.Enabled)
}

func TestNewTracingManager_Disabled(t *testing.T) {
	config := DefaultTracingConfig()
	config.Enabled = false

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	assert.NotNil(t, tm)
	assert.NotNil(t, tm.Tracer())
}

func TestNewTracingManager_Enabled(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = "" // Use stdout exporter

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	assert.NotNil(t, tm)
	assert.NotNil(t, tm.Tracer())
	assert.NotNil(t, tm.provider)

	// Test shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = tm.Shutdown(ctx)
	assert.NoError(t, err)
}

func TestTracingManager_StartSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StartSpan(ctx, "test_span")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_RouteDecisionSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.RouteDecisionSpan(ctx, "req_123", "route_456")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_ProviderCallSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.ProviderCallSpan(ctx, "req_123", "openai", "gpt-4")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_ToolDispatchSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.ToolDispatchSpan(ctx, "req_123", "search_tool")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_CacheOperationSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.CacheOperationSpan(ctx, "get", "cache_key_123")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_ValidationSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.ValidationSpan(ctx, "req_123", "json_schema")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_StreamingSpan(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StreamingSpan(ctx, "req_123", "openai")

	assert.NotNil(t, spanCtx)
	assert.NotNil(t, span)

	span.End()
}

func TestTracingManager_AddSpanAttributes(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StartSpan(ctx, "test_span")

	// Add attributes
	tm.AddSpanAttributes(spanCtx,
		attribute.String("test_key", "test_value"),
		attribute.Int("test_number", 42),
	)

	span.End()
}

func TestTracingManager_AddSpanEvent(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StartSpan(ctx, "test_span")

	// Add event
	tm.AddSpanEvent(spanCtx, "test_event",
		attribute.String("event_key", "event_value"),
	)

	span.End()
}

func TestTracingManager_RecordError(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StartSpan(ctx, "test_span")

	// Record error
	testErr := assert.AnError
	tm.RecordError(spanCtx, testErr)

	span.End()
}

func TestTracingManager_SetSpanStatus(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	spanCtx, span := tm.StartSpan(ctx, "test_span")

	// Set status
	tm.SetSpanStatus(spanCtx, codes.Ok, "success")

	span.End()
}

func TestTraceMiddleware(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	middleware := NewTraceMiddleware(tm)

	// Create test handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check that request ID is in context
		requestID := r.Context().Value("request_id")
		assert.NotNil(t, requestID)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Wrap with middleware
	wrappedHandler := middleware.Middleware(handler)

	// Create test request
	req := httptest.NewRequest("POST", "/v1/chat", nil)
	req.Header.Set("X-Request-ID", "test_request_123")

	recorder := httptest.NewRecorder()

	// Execute request
	wrappedHandler.ServeHTTP(recorder, req)

	// Verify response
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "OK", recorder.Body.String())
}

func TestTraceMiddleware_GeneratesRequestID(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	middleware := NewTraceMiddleware(tm)

	// Create test handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check that request ID was generated
		requestID := r.Context().Value("request_id")
		assert.NotNil(t, requestID)

		requestIDStr, ok := requestID.(string)
		assert.True(t, ok)
		assert.Contains(t, requestIDStr, "req_")

		w.WriteHeader(http.StatusOK)
	})

	// Wrap with middleware
	wrappedHandler := middleware.Middleware(handler)

	// Create test request without request ID
	req := httptest.NewRequest("GET", "/test", nil)
	recorder := httptest.NewRecorder()

	// Execute request
	wrappedHandler.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
}

func TestRequestTracker(t *testing.T) {
	config := DefaultTracingConfig()
	config.OTLPEndpoint = ""

	tm, err := NewTracingManager(config)
	require.NoError(t, err)
	defer tm.Shutdown(context.Background())

	ctx := context.Background()
	tracker := NewRequestTracker(ctx, tm, "req_123", "route_456")

	assert.Equal(t, "req_123", tracker.RequestID)
	assert.Equal(t, "route_456", tracker.RouteID)
	assert.NotNil(t, tracker.Context())
	assert.WithinDuration(t, time.Now(), tracker.StartTime, time.Second)

	// Test adding attributes and events
	tracker.AddAttribute("test_key", "test_value")
	tracker.AddEvent("test_event", attribute.String("event_key", "event_value"))

	// Test recording error
	tracker.RecordError(assert.AnError)

	// Finish tracker
	tracker.Finish()
}

func TestAttributeHelpers(t *testing.T) {
	tests := []struct {
		name     string
		attr     attribute.KeyValue
		expected string
	}{
		{"RequestID", RequestIDAttr("req_123"), "req_123"},
		{"RouteID", RouteIDAttr("route_456"), "route_456"},
		{"Provider", ProviderAttr("openai"), "openai"},
		{"Model", ModelAttr("gpt-4"), "gpt-4"},
		{"ToolName", ToolNameAttr("search"), "search"},
		{"CacheKey", CacheKeyAttr("cache_123"), "cache_123"},
		{"ErrorCode", ErrorCodeAttr("rate_limited"), "rate_limited"},
		{"ValidationResult", ValidationResultAttr("valid"), "valid"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, test.attr.Value.AsString())
		})
	}
}

func TestNumericAttributeHelpers(t *testing.T) {
	cacheHit := CacheHitAttr(true)
	assert.True(t, cacheHit.Value.AsBool())

	tokenCount := TokenCountAttr(100)
	assert.Equal(t, int64(100), tokenCount.Value.AsInt64())

	cost := CostUSDAttr(0.002)
	assert.Equal(t, 0.002, cost.Value.AsFloat64())

	latency := LatencyMSAttr(500 * time.Millisecond)
	assert.Equal(t, int64(500), latency.Value.AsInt64())
}

func TestStdoutExporter(t *testing.T) {
	exporter := &stdoutExporter{}

	// Test shutdown
	err := exporter.Shutdown(context.Background())
	assert.NoError(t, err)
}

func TestGenerateRequestID(t *testing.T) {
	id1 := generateRequestID()
	time.Sleep(1 * time.Nanosecond) // Ensure different timestamps
	id2 := generateRequestID()

	assert.Contains(t, id1, "req_")
	assert.Contains(t, id2, "req_")
	assert.NotEqual(t, id1, id2)
}
