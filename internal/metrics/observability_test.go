package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultObservabilityConfig(t *testing.T) {
	config := DefaultObservabilityConfig()

	assert.True(t, config.MetricsEnabled)
	assert.Equal(t, "9090", config.MetricsPort)
	assert.True(t, config.TracingConfig.Enabled)
	assert.Equal(t, slog.LevelInfo, config.LoggingConfig.Level)
	assert.True(t, config.LoggingConfig.RedactPII)
	assert.False(t, config.LoggingConfig.LogPrompts)
}

func TestNewObservabilityManager(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = "" // Use stdout exporter

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	assert.NotNil(t, om)

	// Check components are initialized
	assert.NotNil(t, om.Prometheus())
	assert.NotNil(t, om.Tracing())
	assert.NotNil(t, om.Logger())
	assert.NotNil(t, om.StreamTracker())
	assert.NotNil(t, om.QueueTracker())

	// Test shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = om.Stop(ctx)
	assert.NoError(t, err)
}

func TestNewObservabilityManager_MetricsDisabled(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.MetricsEnabled = false
	config.TracingConfig.OTLPEndpoint = ""

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	assert.NotNil(t, om)

	// Metrics components should be nil
	assert.Nil(t, om.Prometheus())
	assert.Nil(t, om.StreamTracker())
	assert.Nil(t, om.QueueTracker())

	// Other components should still be available
	assert.NotNil(t, om.Tracing())
	assert.NotNil(t, om.Logger())
}

func TestObservabilityManager_StartStop(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = ""
	config.MetricsPort = "0" // Use random port for testing

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)

	ctx := context.Background()

	// Start
	err = om.Start(ctx)
	assert.NoError(t, err)

	// Give it a moment to start
	time.Sleep(100 * time.Millisecond)

	// Stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = om.Stop(ctx)
	assert.NoError(t, err)
}

func TestObservabilityManager_CreateMiddleware(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = ""

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	defer om.Stop(context.Background())

	middleware := om.CreateMiddleware()
	assert.NotNil(t, middleware)

	// Test that middleware can be applied
	testHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}

	wrappedHandler := middleware(http.HandlerFunc(testHandler))
	assert.NotNil(t, wrappedHandler)
}

func TestRequestObserver(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = ""

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	defer om.Stop(context.Background())

	ctx := context.Background()
	observer := om.NewRequestObserver(ctx, "req_123", "openai", "gpt-4", "route_1", "tenant_1")

	assert.NotNil(t, observer)
	assert.Equal(t, "req_123", observer.requestID)
	assert.NotNil(t, observer.Context())

	// Test adding attributes
	observer.AddAttribute("test_key", "test_value")

	// Test adding events
	observer.AddEvent("test_event", map[string]interface{}{
		"event_key": "event_value",
	})

	// Test recording tokens
	observer.RecordTokens(100, 50)

	// Test recording cost
	observer.RecordCost(0.002, true)

	// Test cache operations
	observer.RecordCacheHit()
	observer.RecordCacheMiss()

	// Test error recording
	testErr := assert.AnError
	observer.RecordError(testErr, "test_error")

	// Finish observation
	observer.Finish()
}

func TestRequestObserver_WithoutComponents(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.MetricsEnabled = false
	config.TracingConfig.Enabled = false

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	defer om.Stop(context.Background())

	ctx := context.Background()
	observer := om.NewRequestObserver(ctx, "req_123", "openai", "gpt-4", "route_1", "tenant_1")

	assert.NotNil(t, observer)

	// These should not panic even with components disabled
	observer.AddAttribute("test_key", "test_value")
	observer.AddEvent("test_event", map[string]interface{}{})
	observer.RecordTokens(100, 50)
	observer.RecordCost(0.002, true)
	observer.RecordCacheHit()
	observer.RecordCacheMiss()
	observer.RecordError(assert.AnError, "test_error")
	observer.Finish()
}

func TestStreamObserver(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = ""

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	defer om.Stop(context.Background())

	observer := om.NewStreamObserver("req_123", "tenant_1")

	assert.NotNil(t, observer)
	assert.Equal(t, "req_123", observer.requestID)
	assert.Equal(t, "tenant_1", observer.tenant)

	// Check that stream was started
	activeStreams := om.StreamTracker().GetActiveStreams("tenant_1")
	assert.Equal(t, 1, activeStreams)

	// Finish stream
	observer.Finish()

	// Check that stream was ended
	activeStreams = om.StreamTracker().GetActiveStreams("tenant_1")
	assert.Equal(t, 0, activeStreams)
}

func TestStreamObserver_WithoutComponents(t *testing.T) {
	config := DefaultObservabilityConfig()
	config.MetricsEnabled = false

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)
	defer om.Stop(context.Background())

	observer := om.NewStreamObserver("req_123", "tenant_1")

	assert.NotNil(t, observer)

	// Should not panic even with components disabled
	observer.Finish()
}

func TestBoolToInt(t *testing.T) {
	assert.Equal(t, 1, boolToInt(true))
	assert.Equal(t, 0, boolToInt(false))
}

func TestObservabilityManager_Integration(t *testing.T) {
	// Test that all components work together
	config := DefaultObservabilityConfig()
	config.TracingConfig.OTLPEndpoint = ""
	config.MetricsPort = "0" // Random port

	om, err := NewObservabilityManager(config)
	require.NoError(t, err)

	ctx := context.Background()

	// Start observability
	err = om.Start(ctx)
	require.NoError(t, err)

	// Create a request observer
	observer := om.NewRequestObserver(ctx, "req_123", "openai", "gpt-4", "route_1", "tenant_1")

	// Simulate a request lifecycle
	observer.AddAttribute("user_id", "user_456")
	observer.AddEvent("request_started", map[string]interface{}{
		"timestamp": time.Now().Unix(),
	})

	// Simulate processing
	time.Sleep(10 * time.Millisecond)

	observer.RecordTokens(100, 50)
	observer.RecordCost(0.002, false)
	observer.RecordCacheHit()

	observer.AddEvent("request_completed", map[string]interface{}{
		"success": true,
	})

	observer.Finish()

	// Create a stream observer
	streamObserver := om.NewStreamObserver("stream_123", "tenant_1")
	time.Sleep(5 * time.Millisecond)
	streamObserver.Finish()

	// Stop observability
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = om.Stop(ctx)
	assert.NoError(t, err)
}
