package metrics

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// PrometheusCollector implements Prometheus metrics collection
type PrometheusCollector struct {
	// Request metrics
	requestsTotal *prometheus.CounterVec
	errorsTotal   *prometheus.CounterVec
	latency       *prometheus.HistogramVec

	// Token and cost metrics
	tokensTotal *prometheus.CounterVec
	costUSD     *prometheus.CounterVec

	// Cache metrics
	cacheHitsTotal   *prometheus.CounterVec
	cacheMissesTotal *prometheus.CounterVec

	// Operational metrics
	activeStreams *prometheus.GaugeVec
	queueDepth    *prometheus.GaugeVec

	// Registry
	registry *prometheus.Registry
	mutex    sync.RWMutex
}

// NewPrometheusCollector creates a new Prometheus metrics collector
func NewPrometheusCollector() *PrometheusCollector {
	registry := prometheus.NewRegistry()

	// Request metrics
	requestsTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_requests_total",
			Help: "Total number of LLM requests",
		},
		[]string{"provider", "model", "route", "tenant"},
	)

	errorsTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_errors_total",
			Help: "Total number of LLM errors",
		},
		[]string{"code", "provider", "model", "tenant"},
	)

	latency := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "llm_latency_seconds",
			Help:    "LLM request latency in seconds",
			Buckets: []float64{0.1, 0.3, 0.5, 1.0, 2.0, 5.0, 10.0, 30.0},
		},
		[]string{"provider", "model", "route", "tenant"},
	)

	// Token and cost metrics
	tokensTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_tokens_total",
			Help: "Total number of tokens processed",
		},
		[]string{"role", "provider", "model", "tenant"},
	)

	costUSD := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_cost_usd",
			Help: "Total cost in USD",
		},
		[]string{"provider", "model", "tenant", "estimated"},
	)

	// Cache metrics
	cacheHitsTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_cache_hits_total",
			Help: "Total number of cache hits",
		},
		[]string{"tenant"},
	)

	cacheMissesTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_cache_misses_total",
			Help: "Total number of cache misses",
		},
		[]string{"tenant"},
	)

	// Operational metrics
	activeStreams := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "llm_active_streams",
			Help: "Number of active streaming connections",
		},
		[]string{"tenant"},
	)

	queueDepth := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "llm_queue_depth",
			Help: "Current queue depth for processing requests",
		},
		[]string{"queue_type"},
	)

	// Register all metrics
	registry.MustRegister(
		requestsTotal,
		errorsTotal,
		latency,
		tokensTotal,
		costUSD,
		cacheHitsTotal,
		cacheMissesTotal,
		activeStreams,
		queueDepth,
	)

	return &PrometheusCollector{
		requestsTotal:    requestsTotal,
		errorsTotal:      errorsTotal,
		latency:          latency,
		tokensTotal:      tokensTotal,
		costUSD:          costUSD,
		cacheHitsTotal:   cacheHitsTotal,
		cacheMissesTotal: cacheMissesTotal,
		activeStreams:    activeStreams,
		queueDepth:       queueDepth,
		registry:         registry,
	}
}

// RequestMetrics represents metrics for a single request
type RequestMetrics struct {
	Provider  string
	Model     string
	Route     string
	Tenant    string
	StartTime time.Time
}

// RecordRequest records a new request
func (pc *PrometheusCollector) RecordRequest(provider, model, route, tenant string) *RequestMetrics {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.requestsTotal.WithLabelValues(provider, model, route, tenant).Inc()

	return &RequestMetrics{
		Provider:  provider,
		Model:     model,
		Route:     route,
		Tenant:    tenant,
		StartTime: time.Now(),
	}
}

// RecordError records an error
func (pc *PrometheusCollector) RecordError(code, provider, model, tenant string) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.errorsTotal.WithLabelValues(code, provider, model, tenant).Inc()
}

// RecordLatency records request latency
func (pc *PrometheusCollector) RecordLatency(rm *RequestMetrics) {
	if rm == nil {
		return
	}

	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	duration := time.Since(rm.StartTime).Seconds()
	pc.latency.WithLabelValues(rm.Provider, rm.Model, rm.Route, rm.Tenant).Observe(duration)
}

// RecordTokens records token usage
func (pc *PrometheusCollector) RecordTokens(role, provider, model, tenant string, count int) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.tokensTotal.WithLabelValues(role, provider, model, tenant).Add(float64(count))
}

// RecordCost records cost in USD
func (pc *PrometheusCollector) RecordCost(provider, model, tenant string, cost float64, estimated bool) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	estimatedStr := strconv.FormatBool(estimated)
	pc.costUSD.WithLabelValues(provider, model, tenant, estimatedStr).Add(cost)
}

// RecordCacheHit records a cache hit
func (pc *PrometheusCollector) RecordCacheHit(tenant string) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.cacheHitsTotal.WithLabelValues(tenant).Inc()
}

// RecordCacheMiss records a cache miss
func (pc *PrometheusCollector) RecordCacheMiss(tenant string) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.cacheMissesTotal.WithLabelValues(tenant).Inc()
}

// SetActiveStreams sets the number of active streams
func (pc *PrometheusCollector) SetActiveStreams(tenant string, count int) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.activeStreams.WithLabelValues(tenant).Set(float64(count))
}

// SetQueueDepth sets the queue depth
func (pc *PrometheusCollector) SetQueueDepth(queueType string, depth int) {
	pc.mutex.Lock()
	defer pc.mutex.Unlock()

	pc.queueDepth.WithLabelValues(queueType).Set(float64(depth))
}

// Handler returns the HTTP handler for the /metrics endpoint
func (pc *PrometheusCollector) Handler() http.Handler {
	return promhttp.HandlerFor(pc.registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
}

// Registry returns the Prometheus registry
func (pc *PrometheusCollector) Registry() *prometheus.Registry {
	return pc.registry
}

// MetricsMiddleware provides HTTP middleware for recording request metrics
type MetricsMiddleware struct {
	collector *PrometheusCollector
}

// NewMetricsMiddleware creates a new metrics middleware
func NewMetricsMiddleware(collector *PrometheusCollector) *MetricsMiddleware {
	return &MetricsMiddleware{
		collector: collector,
	}
}

// Middleware returns the HTTP middleware function
func (mm *MetricsMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract tenant from context or headers
		tenant := extractTenant(r)

		// Start request metrics
		rm := mm.collector.RecordRequest("gateway", "http", r.URL.Path, tenant)

		// Wrap response writer to capture status code
		wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}

		// Process request
		next.ServeHTTP(wrapped, r)

		// Record latency
		mm.collector.RecordLatency(rm)

		// Record error if status code indicates error
		if wrapped.statusCode >= 400 {
			errorCode := getErrorCodeFromStatus(wrapped.statusCode)
			mm.collector.RecordError(errorCode, "gateway", "http", tenant)
		}
	})
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// extractTenant extracts tenant ID from request
func extractTenant(r *http.Request) string {
	// Try to get tenant from context first
	if tenant := r.Context().Value("tenant_id"); tenant != nil {
		if tenantStr, ok := tenant.(string); ok {
			return tenantStr
		}
	}

	// Try to get from header
	if tenant := r.Header.Get("X-Tenant-ID"); tenant != "" {
		return tenant
	}

	// Default tenant
	return "default"
}

// getErrorCodeFromStatus maps HTTP status codes to error codes
func getErrorCodeFromStatus(status int) string {
	switch status {
	case 400:
		return "invalid_params"
	case 401:
		return "auth_failed"
	case 403:
		return "policy_violation"
	case 408:
		return "timeout"
	case 413:
		return "request_too_large"
	case 429:
		return "rate_limited"
	case 500, 502, 503, 504:
		return "provider_unavailable"
	default:
		return "unknown"
	}
}

// StreamMetricsTracker tracks streaming metrics
type StreamMetricsTracker struct {
	collector   *PrometheusCollector
	activeCount map[string]int
	mutex       sync.RWMutex
}

// NewStreamMetricsTracker creates a new stream metrics tracker
func NewStreamMetricsTracker(collector *PrometheusCollector) *StreamMetricsTracker {
	return &StreamMetricsTracker{
		collector:   collector,
		activeCount: make(map[string]int),
	}
}

// StartStream records the start of a streaming connection
func (smt *StreamMetricsTracker) StartStream(tenant string) {
	smt.mutex.Lock()
	defer smt.mutex.Unlock()

	smt.activeCount[tenant]++
	smt.collector.SetActiveStreams(tenant, smt.activeCount[tenant])
}

// EndStream records the end of a streaming connection
func (smt *StreamMetricsTracker) EndStream(tenant string) {
	smt.mutex.Lock()
	defer smt.mutex.Unlock()

	if count, exists := smt.activeCount[tenant]; exists && count > 0 {
		smt.activeCount[tenant]--
		smt.collector.SetActiveStreams(tenant, smt.activeCount[tenant])
	}
}

// GetActiveStreams returns the number of active streams for a tenant
func (smt *StreamMetricsTracker) GetActiveStreams(tenant string) int {
	smt.mutex.RLock()
	defer smt.mutex.RUnlock()

	return smt.activeCount[tenant]
}

// QueueMetricsTracker tracks queue depth metrics
type QueueMetricsTracker struct {
	collector *PrometheusCollector
	depths    map[string]int
	mutex     sync.RWMutex
}

// NewQueueMetricsTracker creates a new queue metrics tracker
func NewQueueMetricsTracker(collector *PrometheusCollector) *QueueMetricsTracker {
	return &QueueMetricsTracker{
		collector: collector,
		depths:    make(map[string]int),
	}
}

// SetDepth sets the queue depth for a specific queue type
func (qmt *QueueMetricsTracker) SetDepth(queueType string, depth int) {
	qmt.mutex.Lock()
	defer qmt.mutex.Unlock()

	qmt.depths[queueType] = depth
	qmt.collector.SetQueueDepth(queueType, depth)
}

// IncrementDepth increments the queue depth
func (qmt *QueueMetricsTracker) IncrementDepth(queueType string) {
	qmt.mutex.Lock()
	defer qmt.mutex.Unlock()

	qmt.depths[queueType]++
	qmt.collector.SetQueueDepth(queueType, qmt.depths[queueType])
}

// DecrementDepth decrements the queue depth
func (qmt *QueueMetricsTracker) DecrementDepth(queueType string) {
	qmt.mutex.Lock()
	defer qmt.mutex.Unlock()

	if depth, exists := qmt.depths[queueType]; exists && depth > 0 {
		qmt.depths[queueType]--
		qmt.collector.SetQueueDepth(queueType, qmt.depths[queueType])
	}
}

// GetDepth returns the current queue depth
func (qmt *QueueMetricsTracker) GetDepth(queueType string) int {
	qmt.mutex.RLock()
	defer qmt.mutex.RUnlock()

	return qmt.depths[queueType]
}

// MetricsServer provides a standalone metrics server
type MetricsServer struct {
	collector *PrometheusCollector
	server    *http.Server
	port      string
}

// NewMetricsServer creates a new metrics server
func NewMetricsServer(collector *PrometheusCollector, port string) *MetricsServer {
	mux := http.NewServeMux()
	mux.Handle("/metrics", collector.Handler())

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	return &MetricsServer{
		collector: collector,
		server:    server,
		port:      port,
	}
}

// Start starts the metrics server
func (ms *MetricsServer) Start() error {
	return ms.server.ListenAndServe()
}

// Stop stops the metrics server
func (ms *MetricsServer) Stop(ctx context.Context) error {
	return ms.server.Shutdown(ctx)
}

// Port returns the server port
func (ms *MetricsServer) Port() string {
	return ms.port
}
