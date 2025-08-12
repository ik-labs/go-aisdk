package streaming

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// Sentinel errors for better error handling and testing
var (
	ErrStreamManagerClosed = errors.New("stream manager is closed")
	ErrQueueOverflow       = errors.New("stream queue overflow: too many concurrent requests")
	ErrResourcePressure    = errors.New("resource pressure: throttling new streams")
)

// StreamManager manages multiple concurrent streams with resource limits
type StreamManager struct {
	maxConcurrentStreams int64
	currentStreams       int64
	streamQueue          chan *streamRequest
	heartbeatInterval    time.Duration
	mu                   sync.RWMutex
	activeStreams        map[string]*managedStream
	closed               bool
}

// streamRequest represents a request to create a new stream
type streamRequest struct {
	config   StreamConfig
	response chan streamResponse
}

// streamResponse represents the response to a stream creation request
type streamResponse struct {
	stream Stream
	error  error
}

// managedStream wraps a stream with management metadata
type managedStream struct {
	stream        Stream
	lastHeartbeat time.Time
	created       time.Time
	requestID     string
}

// StreamManagerConfig holds configuration for the stream manager
type StreamManagerConfig struct {
	MaxConcurrentStreams int
	QueueSize            int
	HeartbeatInterval    time.Duration
	StreamTimeout        time.Duration
}

// DefaultStreamManagerConfig returns default configuration
func DefaultStreamManagerConfig() StreamManagerConfig {
	return StreamManagerConfig{
		MaxConcurrentStreams: 200,
		QueueSize:            1000,
		HeartbeatInterval:    20 * time.Second,
		StreamTimeout:        30 * time.Second,
	}
}

// NewStreamManager creates a new stream manager
func NewStreamManager(config StreamManagerConfig) *StreamManager {
	if config.MaxConcurrentStreams <= 0 {
		config.MaxConcurrentStreams = DefaultStreamManagerConfig().MaxConcurrentStreams
	}
	if config.QueueSize <= 0 {
		config.QueueSize = DefaultStreamManagerConfig().QueueSize
	}
	if config.HeartbeatInterval <= 0 {
		config.HeartbeatInterval = DefaultStreamManagerConfig().HeartbeatInterval
	}

	sm := &StreamManager{
		maxConcurrentStreams: int64(config.MaxConcurrentStreams),
		streamQueue:          make(chan *streamRequest, config.QueueSize),
		heartbeatInterval:    config.HeartbeatInterval,
		activeStreams:        make(map[string]*managedStream),
	}

	// Start the stream processor
	go sm.processStreamRequests()

	// Start the heartbeat manager
	go sm.manageHeartbeats()

	return sm
}

// CreateStream creates a new managed stream
func (sm *StreamManager) CreateStream(ctx context.Context, config StreamConfig) (Stream, error) {
	if sm.isClosed() {
		return nil, ErrStreamManagerClosed
	}

	// Check if we're at capacity
	current := atomic.LoadInt64(&sm.currentStreams)
	if current >= sm.maxConcurrentStreams {
		// Try to queue the request
		req := &streamRequest{
			config:   config,
			response: make(chan streamResponse, 1),
		}

		select {
		case sm.streamQueue <- req:
			// Queued successfully, wait for response
			select {
			case resp := <-req.response:
				return resp.stream, resp.error
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		default:
			// Queue is full
			return nil, ErrQueueOverflow
		}
	}

	// Create stream directly
	return sm.createStreamDirect(ctx, config)
}

// createStreamDirect creates a stream without queueing
func (sm *StreamManager) createStreamDirect(ctx context.Context, config StreamConfig) (Stream, error) {
	// Increment counter
	atomic.AddInt64(&sm.currentStreams, 1)

	// Create the underlying stream
	stream := NewStream(ctx, config)

	// Wrap it in a managed stream
	managed := &managedStream{
		stream:        stream,
		lastHeartbeat: time.Now(),
		created:       time.Now(),
		requestID:     config.RequestID,
	}

	// Register the stream
	sm.mu.Lock()
	sm.activeStreams[config.RequestID] = managed
	sm.mu.Unlock()

	// Create a wrapper that handles cleanup
	wrapper := &managedStreamWrapper{
		Stream:  stream,
		manager: sm,
		managed: managed,
	}

	return wrapper, nil
}

// processStreamRequests processes queued stream requests
func (sm *StreamManager) processStreamRequests() {
	for req := range sm.streamQueue {
		if sm.isClosed() {
			req.response <- streamResponse{error: ErrStreamManagerClosed}
			continue
		}

		// Wait for capacity
		for atomic.LoadInt64(&sm.currentStreams) >= sm.maxConcurrentStreams {
			time.Sleep(10 * time.Millisecond)
			if sm.isClosed() {
				req.response <- streamResponse{error: ErrStreamManagerClosed}
				break
			}
		}

		// Create the stream
		stream, err := sm.createStreamDirect(context.Background(), req.config)
		req.response <- streamResponse{stream: stream, error: err}
	}
}

// manageHeartbeats manages heartbeats for all active streams
func (sm *StreamManager) manageHeartbeats() {
	ticker := time.NewTicker(sm.heartbeatInterval)
	defer ticker.Stop()

	for range ticker.C {
		if sm.isClosed() {
			return
		}
		sm.sendHeartbeats()
	}
}

// sendHeartbeats sends heartbeats to all active streams
func (sm *StreamManager) sendHeartbeats() {
	sm.mu.RLock()
	streams := make([]*managedStream, 0, len(sm.activeStreams))
	for _, managed := range sm.activeStreams {
		streams = append(streams, managed)
	}
	sm.mu.RUnlock()

	now := time.Now()
	for _, managed := range streams {
		// Check if stream is still active
		select {
		case <-managed.stream.Context().Done():
			// Stream is closed, remove it
			sm.removeStream(managed.requestID)
			continue
		default:
		}

		// Send heartbeat if enough time has passed
		if now.Sub(managed.lastHeartbeat) >= sm.heartbeatInterval {
			// Try to send a heartbeat event
			if writer, ok := managed.stream.(*streamImpl); ok {
				writer.Send(types.EventTypeHeartbeat, types.HeartbeatEvent{
					Timestamp: now,
					Message:   "Connection heartbeat",
				})
			}
			managed.lastHeartbeat = now
		}
	}
}

// removeStream removes a stream from management
func (sm *StreamManager) removeStream(requestID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if _, exists := sm.activeStreams[requestID]; exists {
		delete(sm.activeStreams, requestID)
		atomic.AddInt64(&sm.currentStreams, -1)
	}
}

// GetStats returns current stream statistics
func (sm *StreamManager) GetStats() StreamStats {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return StreamStats{
		ActiveStreams:  int(atomic.LoadInt64(&sm.currentStreams)),
		MaxStreams:     int(sm.maxConcurrentStreams),
		QueuedRequests: len(sm.streamQueue),
		QueueCapacity:  cap(sm.streamQueue),
		TotalStreams:   len(sm.activeStreams),
	}
}

// StreamStats holds stream manager statistics
type StreamStats struct {
	ActiveStreams  int `json:"active_streams"`
	MaxStreams     int `json:"max_streams"`
	QueuedRequests int `json:"queued_requests"`
	QueueCapacity  int `json:"queue_capacity"`
	TotalStreams   int `json:"total_streams"`
}

// Close closes the stream manager and all active streams
func (sm *StreamManager) Close() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.closed {
		return nil
	}

	sm.closed = true

	// Close the queue
	close(sm.streamQueue)

	// Close all active streams
	for _, managed := range sm.activeStreams {
		managed.stream.Close()
	}

	// Clear the map
	sm.activeStreams = make(map[string]*managedStream)
	atomic.StoreInt64(&sm.currentStreams, 0)

	return nil
}

// isClosed checks if the manager is closed
func (sm *StreamManager) isClosed() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.closed
}

// managedStreamWrapper wraps a stream to handle cleanup
type managedStreamWrapper struct {
	Stream
	manager *StreamManager
	managed *managedStream
	closed  bool
	mu      sync.Mutex
}

// Close closes the wrapped stream and cleans up
func (w *managedStreamWrapper) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}

	w.closed = true

	// Close the underlying stream
	err := w.Stream.Close()

	// Remove from manager
	w.manager.removeStream(w.managed.requestID)

	return err
}

// ResourceMonitor monitors system resources and provides backpressure
type ResourceMonitor struct {
	maxMemoryMB        int64
	maxGoroutines      int
	checkInterval      time.Duration
	memoryThreshold    float64
	goroutineThreshold float64
	mu                 sync.RWMutex
	metrics            ResourceMetrics
	callbacks          []ResourceCallback
	done               chan struct{}
}

// ResourceMetrics holds current resource usage metrics
type ResourceMetrics struct {
	MemoryUsageMB        int64     `json:"memory_usage_mb"`
	GoroutineCount       int       `json:"goroutine_count"`
	MemoryUtilization    float64   `json:"memory_utilization"`
	GoroutineUtilization float64   `json:"goroutine_utilization"`
	LastUpdated          time.Time `json:"last_updated"`
}

// ResourceCallback is called when resource thresholds are exceeded
type ResourceCallback func(metrics ResourceMetrics, exceeded []string)

// ResourceMonitorConfig holds configuration for resource monitoring
type ResourceMonitorConfig struct {
	MaxMemoryMB        int64
	MaxGoroutines      int
	CheckInterval      time.Duration
	MemoryThreshold    float64 // 0.0-1.0
	GoroutineThreshold float64 // 0.0-1.0
}

// DefaultResourceMonitorConfig returns default resource monitor configuration
func DefaultResourceMonitorConfig() ResourceMonitorConfig {
	return ResourceMonitorConfig{
		MaxMemoryMB:        512,  // 512MB
		MaxGoroutines:      1000, // 1000 goroutines
		CheckInterval:      5 * time.Second,
		MemoryThreshold:    0.8, // 80%
		GoroutineThreshold: 0.8, // 80%
	}
}

// NewResourceMonitor creates a new resource monitor
func NewResourceMonitor(config ResourceMonitorConfig) *ResourceMonitor {
	if config.MaxMemoryMB <= 0 {
		config.MaxMemoryMB = DefaultResourceMonitorConfig().MaxMemoryMB
	}
	if config.MaxGoroutines <= 0 {
		config.MaxGoroutines = DefaultResourceMonitorConfig().MaxGoroutines
	}
	if config.CheckInterval <= 0 {
		config.CheckInterval = DefaultResourceMonitorConfig().CheckInterval
	}
	if config.MemoryThreshold <= 0 || config.MemoryThreshold > 1 {
		config.MemoryThreshold = DefaultResourceMonitorConfig().MemoryThreshold
	}
	if config.GoroutineThreshold <= 0 || config.GoroutineThreshold > 1 {
		config.GoroutineThreshold = DefaultResourceMonitorConfig().GoroutineThreshold
	}

	rm := &ResourceMonitor{
		maxMemoryMB:        config.MaxMemoryMB,
		maxGoroutines:      config.MaxGoroutines,
		checkInterval:      config.CheckInterval,
		memoryThreshold:    config.MemoryThreshold,
		goroutineThreshold: config.GoroutineThreshold,
		callbacks:          make([]ResourceCallback, 0),
		done:               make(chan struct{}),
	}

	// Start monitoring
	go rm.monitor()

	return rm
}

// AddCallback adds a callback for resource threshold violations
func (rm *ResourceMonitor) AddCallback(callback ResourceCallback) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.callbacks = append(rm.callbacks, callback)
}

// GetMetrics returns current resource metrics
func (rm *ResourceMonitor) GetMetrics() ResourceMetrics {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.metrics
}

// ShouldThrottle returns true if requests should be throttled due to resource pressure
func (rm *ResourceMonitor) ShouldThrottle() bool {
	metrics := rm.GetMetrics()
	return metrics.MemoryUtilization > rm.memoryThreshold ||
		metrics.GoroutineUtilization > rm.goroutineThreshold
}

// monitor runs the resource monitoring loop
func (rm *ResourceMonitor) monitor() {
	ticker := time.NewTicker(rm.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			rm.updateMetrics()
		case <-rm.done:
			return
		}
	}
}

// Close shuts down the resource monitor
func (rm *ResourceMonitor) Close() error {
	select {
	case <-rm.done:
		// Already closed
		return nil
	default:
		close(rm.done)
		return nil
	}
}

// updateMetrics updates current resource metrics
func (rm *ResourceMonitor) updateMetrics() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	memoryUsage := int64(memStats.Alloc / (1024 * 1024)) // Convert to MB
	goroutineCount := runtime.NumGoroutine()

	memoryUtil := float64(memoryUsage) / float64(rm.maxMemoryMB)
	goroutineUtil := float64(goroutineCount) / float64(rm.maxGoroutines)

	metrics := ResourceMetrics{
		MemoryUsageMB:        memoryUsage,
		GoroutineCount:       goroutineCount,
		MemoryUtilization:    memoryUtil,
		GoroutineUtilization: goroutineUtil,
		LastUpdated:          time.Now(),
	}

	rm.mu.Lock()
	rm.metrics = metrics
	callbacks := make([]ResourceCallback, len(rm.callbacks))
	copy(callbacks, rm.callbacks)
	rm.mu.Unlock()

	// Check thresholds and call callbacks
	var exceeded []string
	if memoryUtil > rm.memoryThreshold {
		exceeded = append(exceeded, "memory")
	}
	if goroutineUtil > rm.goroutineThreshold {
		exceeded = append(exceeded, "goroutines")
	}

	if len(exceeded) > 0 {
		for _, callback := range callbacks {
			callback(metrics, exceeded)
		}
	}
}

// BackpressureManager combines stream management with resource monitoring
type BackpressureManager struct {
	streamManager   *StreamManager
	resourceMonitor *ResourceMonitor
	throttleEnabled bool
	mu              sync.RWMutex
}

// BackpressureConfig holds configuration for backpressure management
type BackpressureConfig struct {
	StreamManager   StreamManagerConfig
	ResourceMonitor ResourceMonitorConfig
	ThrottleEnabled bool
}

// NewBackpressureManager creates a new backpressure manager
func NewBackpressureManager(config BackpressureConfig) *BackpressureManager {
	sm := NewStreamManager(config.StreamManager)
	rm := NewResourceMonitor(config.ResourceMonitor)

	bm := &BackpressureManager{
		streamManager:   sm,
		resourceMonitor: rm,
		throttleEnabled: config.ThrottleEnabled,
	}

	// Add resource callback to throttle streams
	rm.AddCallback(func(metrics ResourceMetrics, exceeded []string) {
		if bm.isThrottleEnabled() {
			// TODO: Inject logger and use structured logging
			// Example: logger.Warn("Resource pressure detected",
			//   "exceeded", exceeded,
			//   "memory_utilization", metrics.MemoryUtilization,
			//   "goroutine_utilization", metrics.GoroutineUtilization)
		}
	})

	return bm
}

// CreateStream creates a new stream with backpressure control
func (bm *BackpressureManager) CreateStream(ctx context.Context, config StreamConfig) (Stream, error) {
	// Check resource pressure
	if bm.isThrottleEnabled() && bm.resourceMonitor.ShouldThrottle() {
		return nil, ErrResourcePressure
	}

	return bm.streamManager.CreateStream(ctx, config)
}

// GetStats returns combined statistics
func (bm *BackpressureManager) GetStats() BackpressureStats {
	return BackpressureStats{
		StreamStats:     bm.streamManager.GetStats(),
		ResourceMetrics: bm.resourceMonitor.GetMetrics(),
		ThrottleEnabled: bm.isThrottleEnabled(),
		ShouldThrottle:  bm.resourceMonitor.ShouldThrottle(),
	}
}

// BackpressureStats holds combined backpressure statistics
type BackpressureStats struct {
	StreamStats     StreamStats     `json:"stream_stats"`
	ResourceMetrics ResourceMetrics `json:"resource_metrics"`
	ThrottleEnabled bool            `json:"throttle_enabled"`
	ShouldThrottle  bool            `json:"should_throttle"`
}

// SetThrottleEnabled enables or disables throttling
func (bm *BackpressureManager) SetThrottleEnabled(enabled bool) {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	bm.throttleEnabled = enabled
}

// isThrottleEnabled checks if throttling is enabled
func (bm *BackpressureManager) isThrottleEnabled() bool {
	bm.mu.RLock()
	defer bm.mu.RUnlock()
	return bm.throttleEnabled
}

// Close closes the backpressure manager
func (bm *BackpressureManager) Close() error {
	var firstErr error

	// Close stream manager
	if err := bm.streamManager.Close(); err != nil {
		firstErr = err
	}

	// Close resource monitor
	if bm.resourceMonitor != nil {
		if err := bm.resourceMonitor.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}
