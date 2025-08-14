package metrics

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	// Service name for tracing
	ServiceName = "go-ai-sdk"

	// Span names
	SpanRouteDecision  = "route_decision"
	SpanProviderCall   = "provider_call"
	SpanToolDispatch   = "tool_dispatch"
	SpanCacheOperation = "cache_operation"
	SpanValidation     = "validation"
	SpanStreaming      = "streaming"
)

// TracingConfig holds configuration for OpenTelemetry tracing
type TracingConfig struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	OTLPEndpoint   string
	SampleRate     float64
	Enabled        bool
}

// DefaultTracingConfig returns default tracing configuration
func DefaultTracingConfig() TracingConfig {
	return TracingConfig{
		ServiceName:    ServiceName,
		ServiceVersion: "1.0.0",
		Environment:    "development",
		SampleRate:     1.0, // Sample all traces by default
		Enabled:        true,
	}
}

// TracingManager manages OpenTelemetry tracing
type TracingManager struct {
	tracer   trace.Tracer
	provider *sdktrace.TracerProvider
	config   TracingConfig
}

// NewTracingManager creates a new tracing manager
func NewTracingManager(config TracingConfig) (*TracingManager, error) {
	if !config.Enabled {
		return &TracingManager{
			tracer: trace.NewNoopTracerProvider().Tracer(config.ServiceName),
			config: config,
		}, nil
	}

	// Create resource
	res, err := resource.New(context.Background(),
		resource.WithAttributes(
			attribute.String("service.name", config.ServiceName),
			attribute.String("service.version", config.ServiceVersion),
			attribute.String("environment", config.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create exporter
	var exporter sdktrace.SpanExporter
	if config.OTLPEndpoint != "" {
		exporter, err = otlptracehttp.New(context.Background(),
			otlptracehttp.WithEndpoint(config.OTLPEndpoint),
		)
		if err != nil {
			return nil, fmt.Errorf("failed to create OTLP exporter: %w", err)
		}
	} else {
		// Use stdout exporter for development
		exporter = &stdoutExporter{}
	}

	// Create tracer provider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(exporter),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(config.SampleRate)),
	)

	// Set global tracer provider
	otel.SetTracerProvider(provider)

	// Create tracer
	tracer := provider.Tracer(config.ServiceName)

	return &TracingManager{
		tracer:   tracer,
		provider: provider,
		config:   config,
	}, nil
}

// Tracer returns the OpenTelemetry tracer
func (tm *TracingManager) Tracer() trace.Tracer {
	return tm.tracer
}

// Shutdown shuts down the tracing manager
func (tm *TracingManager) Shutdown(ctx context.Context) error {
	if tm.provider != nil {
		return tm.provider.Shutdown(ctx)
	}
	return nil
}

// StartSpan starts a new span with common attributes
func (tm *TracingManager) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, name, opts...)
}

// RouteDecisionSpan creates a span for route decision operations
func (tm *TracingManager) RouteDecisionSpan(ctx context.Context, requestID, routeID string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanRouteDecision,
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("route_id", routeID),
		),
	)
}

// ProviderCallSpan creates a span for provider API calls
func (tm *TracingManager) ProviderCallSpan(ctx context.Context, requestID, provider, model string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanProviderCall,
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("provider", provider),
			attribute.String("model", model),
		),
	)
}

// ToolDispatchSpan creates a span for tool dispatch operations
func (tm *TracingManager) ToolDispatchSpan(ctx context.Context, requestID, toolName string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanToolDispatch,
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("tool_name", toolName),
		),
	)
}

// CacheOperationSpan creates a span for cache operations
func (tm *TracingManager) CacheOperationSpan(ctx context.Context, operation, cacheKey string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanCacheOperation,
		trace.WithAttributes(
			attribute.String("cache.operation", operation),
			attribute.String("cache.key", cacheKey),
		),
	)
}

// ValidationSpan creates a span for validation operations
func (tm *TracingManager) ValidationSpan(ctx context.Context, requestID, validationType string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanValidation,
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("validation.type", validationType),
		),
	)
}

// StreamingSpan creates a span for streaming operations
func (tm *TracingManager) StreamingSpan(ctx context.Context, requestID, provider string) (context.Context, trace.Span) {
	return tm.tracer.Start(ctx, SpanStreaming,
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("provider", provider),
		),
	)
}

// AddSpanAttributes adds attributes to the current span
func (tm *TracingManager) AddSpanAttributes(ctx context.Context, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	if span != nil {
		span.SetAttributes(attrs...)
	}
}

// AddSpanEvent adds an event to the current span
func (tm *TracingManager) AddSpanEvent(ctx context.Context, name string, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	if span != nil {
		span.AddEvent(name, trace.WithAttributes(attrs...))
	}
}

// RecordError records an error in the current span
func (tm *TracingManager) RecordError(ctx context.Context, err error) {
	span := trace.SpanFromContext(ctx)
	if span != nil && err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
}

// SetSpanStatus sets the status of the current span
func (tm *TracingManager) SetSpanStatus(ctx context.Context, code codes.Code, description string) {
	span := trace.SpanFromContext(ctx)
	if span != nil {
		span.SetStatus(code, description)
	}
}

// TraceMiddleware provides HTTP middleware for tracing
type TraceMiddleware struct {
	tracer *TracingManager
}

// NewTraceMiddleware creates a new trace middleware
func NewTraceMiddleware(tracer *TracingManager) *TraceMiddleware {
	return &TraceMiddleware{
		tracer: tracer,
	}
}

// Middleware returns the HTTP middleware function
func (tm *TraceMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract or generate request ID
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}

		// Start span for HTTP request
		ctx, span := tm.tracer.StartSpan(r.Context(), "http_request",
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.url", r.URL.String()),
				attribute.String("http.route", r.URL.Path),
				attribute.String("request_id", requestID),
			),
		)
		defer span.End()

		// Add request ID to context
		ctx = context.WithValue(ctx, "request_id", requestID)

		// Process request
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestTracker tracks request-level tracing information
type RequestTracker struct {
	RequestID string
	RouteID   string
	StartTime time.Time
	tracer    *TracingManager
	ctx       context.Context
	span      trace.Span
}

// NewRequestTracker creates a new request tracker
func NewRequestTracker(ctx context.Context, tracer *TracingManager, requestID, routeID string) *RequestTracker {
	trackerCtx, span := tracer.StartSpan(ctx, "llm_request",
		trace.WithAttributes(
			attribute.String("request_id", requestID),
			attribute.String("route_id", routeID),
		),
	)

	return &RequestTracker{
		RequestID: requestID,
		RouteID:   routeID,
		StartTime: time.Now(),
		tracer:    tracer,
		ctx:       trackerCtx,
		span:      span,
	}
}

// Context returns the tracker's context
func (rt *RequestTracker) Context() context.Context {
	return rt.ctx
}

// AddAttribute adds an attribute to the request span
func (rt *RequestTracker) AddAttribute(key, value string) {
	rt.span.SetAttributes(attribute.String(key, value))
}

// AddEvent adds an event to the request span
func (rt *RequestTracker) AddEvent(name string, attrs ...attribute.KeyValue) {
	rt.span.AddEvent(name, trace.WithAttributes(attrs...))
}

// RecordError records an error in the request span
func (rt *RequestTracker) RecordError(err error) {
	if err != nil {
		rt.span.RecordError(err)
		rt.span.SetStatus(codes.Error, err.Error())
	}
}

// Finish finishes the request span
func (rt *RequestTracker) Finish() {
	rt.span.SetAttributes(
		attribute.Int64("duration_ms", time.Since(rt.StartTime).Milliseconds()),
	)
	rt.span.End()
}

// stdoutExporter is a simple exporter for development
type stdoutExporter struct{}

func (e *stdoutExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	for _, span := range spans {
		fmt.Printf("Span: %s [%s] %s -> %s\n",
			span.Name(),
			span.SpanContext().TraceID().String(),
			span.StartTime().Format(time.RFC3339),
			span.EndTime().Format(time.RFC3339),
		)
	}
	return nil
}

func (e *stdoutExporter) Shutdown(ctx context.Context) error {
	return nil
}

// generateRequestID generates a unique request ID
func generateRequestID() string {
	return fmt.Sprintf("req_%d", time.Now().UnixNano())
}

// Common attribute keys
const (
	AttrRequestID  = "request_id"
	AttrRouteID    = "route_id"
	AttrProvider   = "provider"
	AttrModel      = "model"
	AttrToolName   = "tool_name"
	AttrCacheKey   = "cache_key"
	AttrCacheHit   = "cache_hit"
	AttrTokenCount = "token_count"
	AttrCostUSD    = "cost_usd"
	AttrLatencyMS  = "latency_ms"
	AttrErrorCode  = "error_code"
	AttrValidation = "validation_result"
)

// Helper functions for common attributes
func RequestIDAttr(requestID string) attribute.KeyValue {
	return attribute.String(AttrRequestID, requestID)
}

func RouteIDAttr(routeID string) attribute.KeyValue {
	return attribute.String(AttrRouteID, routeID)
}

func ProviderAttr(provider string) attribute.KeyValue {
	return attribute.String(AttrProvider, provider)
}

func ModelAttr(model string) attribute.KeyValue {
	return attribute.String(AttrModel, model)
}

func ToolNameAttr(toolName string) attribute.KeyValue {
	return attribute.String(AttrToolName, toolName)
}

func CacheKeyAttr(cacheKey string) attribute.KeyValue {
	return attribute.String(AttrCacheKey, cacheKey)
}

func CacheHitAttr(hit bool) attribute.KeyValue {
	return attribute.Bool(AttrCacheHit, hit)
}

func TokenCountAttr(count int) attribute.KeyValue {
	return attribute.Int(AttrTokenCount, count)
}

func CostUSDAttr(cost float64) attribute.KeyValue {
	return attribute.Float64(AttrCostUSD, cost)
}

func LatencyMSAttr(latency time.Duration) attribute.KeyValue {
	return attribute.Int64(AttrLatencyMS, latency.Milliseconds())
}

func ErrorCodeAttr(code string) attribute.KeyValue {
	return attribute.String(AttrErrorCode, code)
}

func ValidationResultAttr(result string) attribute.KeyValue {
	return attribute.String(AttrValidation, result)
}
