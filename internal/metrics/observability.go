package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/example/go-ai-sdk/internal/logging"
	"go.opentelemetry.io/otel/attribute"
)

// ObservabilityConfig holds configuration for all observability components
type ObservabilityConfig struct {
	// Metrics configuration
	MetricsEnabled bool   `yaml:"metrics_enabled" json:"metrics_enabled"`
	MetricsPort    string `yaml:"metrics_port" json:"metrics_port"`

	// Tracing configuration
	TracingConfig TracingConfig `yaml:"tracing" json:"tracing"`

	// Logging configuration
	LoggingConfig logging.Config `yaml:"logging" json:"logging"`
}

// DefaultObservabilityConfig returns default observability configuration
func DefaultObservabilityConfig() ObservabilityConfig {
	return ObservabilityConfig{
		MetricsEnabled: true,
		MetricsPort:    "9090",
		TracingConfig:  DefaultTracingConfig(),
		LoggingConfig:  *logging.DefaultConfig(),
	}
}

// ObservabilityManager manages all observability components
type ObservabilityManager struct {
	config ObservabilityConfig

	// Components
	prometheus    *PrometheusCollector
	tracing       *TracingManager
	logger        *logging.Logger
	metricsServer *MetricsServer
	streamTracker *StreamMetricsTracker
	queueTracker  *QueueMetricsTracker
}

// NewObservabilityManager creates a new observability manager
func NewObservabilityManager(config ObservabilityConfig) (*ObservabilityManager, error) {
	om := &ObservabilityManager{
		config: config,
	}

	// Initialize Prometheus metrics
	if config.MetricsEnabled {
		om.prometheus = NewPrometheusCollector()
		om.streamTracker = NewStreamMetricsTracker(om.prometheus)
		om.queueTracker = NewQueueMetricsTracker(om.prometheus)

		if config.MetricsPort != "" {
			om.metricsServer = NewMetricsServer(om.prometheus, config.MetricsPort)
		}
	}

	// Initialize tracing
	tracingManager, err := NewTracingManager(config.TracingConfig)
	if err != nil {
		return nil, err
	}
	om.tracing = tracingManager

	// Initialize logging
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: config.LoggingConfig.Level,
	})
	om.logger = logging.NewLogger(&config.LoggingConfig, handler)

	return om, nil
}

// Start starts all observability components
func (om *ObservabilityManager) Start(ctx context.Context) error {
	// Start metrics server if enabled
	if om.metricsServer != nil {
		go func() {
			if err := om.metricsServer.Start(); err != nil && err != http.ErrServerClosed {
				om.logger.Error("Metrics server error", "error", err)
			}
		}()
		om.logger.Info("Metrics server started", "port", om.config.MetricsPort)
	}

	om.logger.Info("Observability manager started")
	return nil
}

// Stop stops all observability components
func (om *ObservabilityManager) Stop(ctx context.Context) error {
	// Stop metrics server
	if om.metricsServer != nil {
		if err := om.metricsServer.Stop(ctx); err != nil {
			om.logger.Error("Error stopping metrics server", "error", err)
		}
	}

	// Stop tracing
	if om.tracing != nil {
		if err := om.tracing.Shutdown(ctx); err != nil {
			om.logger.Error("Error stopping tracing", "error", err)
		}
	}

	om.logger.Info("Observability manager stopped")
	return nil
}

// Prometheus returns the Prometheus collector
func (om *ObservabilityManager) Prometheus() *PrometheusCollector {
	return om.prometheus
}

// Tracing returns the tracing manager
func (om *ObservabilityManager) Tracing() *TracingManager {
	return om.tracing
}

// Logger returns the logger
func (om *ObservabilityManager) Logger() *logging.Logger {
	return om.logger
}

// StreamTracker returns the stream metrics tracker
func (om *ObservabilityManager) StreamTracker() *StreamMetricsTracker {
	return om.streamTracker
}

// QueueTracker returns the queue metrics tracker
func (om *ObservabilityManager) QueueTracker() *QueueMetricsTracker {
	return om.queueTracker
}

// CreateMiddleware creates HTTP middleware that includes all observability components
func (om *ObservabilityManager) CreateMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		var handler http.Handler = next

		// Add tracing middleware
		if om.tracing != nil {
			traceMiddleware := NewTraceMiddleware(om.tracing)
			handler = traceMiddleware.Middleware(handler)
		}

		// Add metrics middleware
		if om.prometheus != nil {
			metricsMiddleware := NewMetricsMiddleware(om.prometheus)
			handler = metricsMiddleware.Middleware(handler)
		}

		return handler
	}
}

// RequestObserver provides observability for individual requests
type RequestObserver struct {
	om        *ObservabilityManager
	requestID string
	startTime time.Time
	tracker   *RequestTracker
	metrics   *RequestMetrics
}

// NewRequestObserver creates a new request observer
func (om *ObservabilityManager) NewRequestObserver(ctx context.Context, requestID, provider, model, route, tenant string) *RequestObserver {
	observer := &RequestObserver{
		om:        om,
		requestID: requestID,
		startTime: time.Now(),
	}

	// Create tracing tracker
	if om.tracing != nil {
		observer.tracker = NewRequestTracker(ctx, om.tracing, requestID, route)
	}

	// Create metrics tracker
	if om.prometheus != nil {
		observer.metrics = om.prometheus.RecordRequest(provider, model, route, tenant)
	}

	return observer
}

// Context returns the observer's context (with tracing)
func (ro *RequestObserver) Context() context.Context {
	if ro.tracker != nil {
		return ro.tracker.Context()
	}
	return context.Background()
}

// AddAttribute adds an attribute to both tracing and logging
func (ro *RequestObserver) AddAttribute(key, value string) {
	if ro.tracker != nil {
		ro.tracker.AddAttribute(key, value)
	}
}

// AddEvent adds an event to tracing
func (ro *RequestObserver) AddEvent(name string, attrs map[string]interface{}) {
	if ro.tracker != nil {
		// Convert map to attribute slice for OpenTelemetry
		attributes := make([]attribute.KeyValue, 0, len(attrs))
		for k, v := range attrs {
			switch val := v.(type) {
			case string:
				attributes = append(attributes, attribute.String(k, val))
			case int:
				attributes = append(attributes, attribute.Int(k, val))
			case int64:
				attributes = append(attributes, attribute.Int64(k, val))
			case float64:
				attributes = append(attributes, attribute.Float64(k, val))
			case bool:
				attributes = append(attributes, attribute.Bool(k, val))
			default:
				attributes = append(attributes, attribute.String(k, fmt.Sprintf("%v", val)))
			}
		}
		ro.tracker.AddEvent(name, attributes...)
	}
}

// RecordError records an error across all observability systems
func (ro *RequestObserver) RecordError(err error, errorCode string) {
	// Record in tracing
	if ro.tracker != nil {
		ro.tracker.RecordError(err)
	}

	// Record in metrics
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordError(errorCode, ro.metrics.Provider, ro.metrics.Model, ro.metrics.Tenant)
	}

	// Log the error
	if ro.om.logger != nil {
		ro.om.logger.LogError(ro.Context(), err, ro.requestID)
	}
}

// RecordTokens records token usage
func (ro *RequestObserver) RecordTokens(promptTokens, completionTokens int) {
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordTokens("prompt", ro.metrics.Provider, ro.metrics.Model, ro.metrics.Tenant, promptTokens)
		ro.om.prometheus.RecordTokens("completion", ro.metrics.Provider, ro.metrics.Model, ro.metrics.Tenant, completionTokens)
	}

	if ro.tracker != nil {
		ro.tracker.AddAttribute("prompt_tokens", string(rune(promptTokens)))
		ro.tracker.AddAttribute("completion_tokens", string(rune(completionTokens)))
	}
}

// RecordCost records cost information
func (ro *RequestObserver) RecordCost(cost float64, estimated bool) {
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordCost(ro.metrics.Provider, ro.metrics.Model, ro.metrics.Tenant, cost, estimated)
	}

	if ro.tracker != nil {
		ro.tracker.AddAttribute("cost_usd", string(rune(int(cost*1000000)))) // Convert to micro-dollars for int representation
		ro.tracker.AddAttribute("cost_estimated", string(rune(boolToInt(estimated))))
	}
}

// RecordCacheHit records a cache hit
func (ro *RequestObserver) RecordCacheHit() {
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordCacheHit(ro.metrics.Tenant)
	}

	if ro.tracker != nil {
		ro.tracker.AddEvent("cache_hit")
	}

	if ro.om.logger != nil {
		ro.om.logger.LogCacheEvent(ro.Context(), ro.requestID, "hit", true)
	}
}

// RecordCacheMiss records a cache miss
func (ro *RequestObserver) RecordCacheMiss() {
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordCacheMiss(ro.metrics.Tenant)
	}

	if ro.tracker != nil {
		ro.tracker.AddEvent("cache_miss")
	}

	if ro.om.logger != nil {
		ro.om.logger.LogCacheEvent(ro.Context(), ro.requestID, "miss", false)
	}
}

// Finish completes the request observation
func (ro *RequestObserver) Finish() {
	// Record final latency
	if ro.om.prometheus != nil && ro.metrics != nil {
		ro.om.prometheus.RecordLatency(ro.metrics)
	}

	// Finish tracing
	if ro.tracker != nil {
		ro.tracker.Finish()
	}
}

// Helper functions
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// StreamObserver provides observability for streaming requests
type StreamObserver struct {
	om        *ObservabilityManager
	requestID string
	tenant    string
	startTime time.Time
}

// NewStreamObserver creates a new stream observer
func (om *ObservabilityManager) NewStreamObserver(requestID, tenant string) *StreamObserver {
	observer := &StreamObserver{
		om:        om,
		requestID: requestID,
		tenant:    tenant,
		startTime: time.Now(),
	}

	// Start stream tracking
	if om.streamTracker != nil {
		om.streamTracker.StartStream(tenant)
	}

	return observer
}

// Finish completes the stream observation
func (so *StreamObserver) Finish() {
	// End stream tracking
	if so.om.streamTracker != nil {
		so.om.streamTracker.EndStream(so.tenant)
	}

	// Log stream completion
	if so.om.logger != nil {
		duration := time.Since(so.startTime)
		so.om.logger.LogStreamEnd(context.Background(), so.requestID, nil, nil, duration)
	}
}
