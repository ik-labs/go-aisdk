package provider

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// StressTestConfig holds configuration for stress testing
type StressTestConfig struct {
	ConcurrentRequests int
	RequestsPerSecond  int
	Duration           time.Duration
	BurstSize          int
	BurstInterval      time.Duration
}

// StressTestResult holds the results of stress testing
type StressTestResult struct {
	TotalRequests      int64            `json:"total_requests"`
	SuccessfulRequests int64            `json:"successful_requests"`
	FailedRequests     int64            `json:"failed_requests"`
	AverageLatency     time.Duration    `json:"average_latency"`
	P95Latency         time.Duration    `json:"p95_latency"`
	P99Latency         time.Duration    `json:"p99_latency"`
	MaxLatency         time.Duration    `json:"max_latency"`
	MinLatency         time.Duration    `json:"min_latency"`
	RequestsPerSecond  float64          `json:"requests_per_second"`
	ErrorsByType       map[string]int64 `json:"errors_by_type"`
	Duration           time.Duration    `json:"duration"`
}

// StressTestRunner runs stress tests against providers
type StressTestRunner struct {
	config StressTestConfig
}

// NewStressTestRunner creates a new stress test runner
func NewStressTestRunner(config StressTestConfig) *StressTestRunner {
	return &StressTestRunner{config: config}
}

// RunBurstTest runs a burst test against a provider
func (r *StressTestRunner) RunBurstTest(ctx context.Context, provider Provider, request types.ChatRequest) (*StressTestResult, error) {
	result := &StressTestResult{
		ErrorsByType: make(map[string]int64),
	}

	var latencies []time.Duration
	var latencyMutex sync.Mutex

	startTime := time.Now()
	endTime := startTime.Add(r.config.Duration)

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, r.config.ConcurrentRequests)

	// Burst ticker
	burstTicker := time.NewTicker(r.config.BurstInterval)
	defer burstTicker.Stop()

	for time.Now().Before(endTime) {
		select {
		case <-burstTicker.C:
			// Send a burst of requests
			for i := 0; i < r.config.BurstSize; i++ {
				select {
				case semaphore <- struct{}{}:
					wg.Add(1)
					go func() {
						defer wg.Done()
						defer func() { <-semaphore }()

						reqStart := time.Now()
						atomic.AddInt64(&result.TotalRequests, 1)

						// Create a copy of the request with unique ID
						req := request
						req.Metadata.RequestID = fmt.Sprintf("burst-%d-%d", time.Now().UnixNano(), i)

						err := r.executeRequest(ctx, provider, req)
						latency := time.Since(reqStart)

						latencyMutex.Lock()
						latencies = append(latencies, latency)
						latencyMutex.Unlock()

						if err != nil {
							atomic.AddInt64(&result.FailedRequests, 1)
							// Handle error counting with mutex since we can't use atomic on map values
							latencyMutex.Lock()
							if apiErr, ok := err.(*types.APIError); ok {
								result.ErrorsByType[string(apiErr.Code)]++
							} else {
								result.ErrorsByType["unknown"]++
							}
							latencyMutex.Unlock()
						} else {
							atomic.AddInt64(&result.SuccessfulRequests, 1)
						}
					}()
				case <-ctx.Done():
					goto cleanup
				default:
					// Semaphore full, skip this request
					continue
				}
			}
		case <-ctx.Done():
			goto cleanup
		}
	}

cleanup:
	wg.Wait()
	result.Duration = time.Since(startTime)

	// Calculate statistics
	if len(latencies) > 0 {
		result.AverageLatency = calculateAverage(latencies)
		result.P95Latency = calculatePercentile(latencies, 95)
		result.P99Latency = calculatePercentile(latencies, 99)
		result.MaxLatency = calculateMax(latencies)
		result.MinLatency = calculateMin(latencies)
	}

	if result.Duration > 0 {
		result.RequestsPerSecond = float64(result.TotalRequests) / result.Duration.Seconds()
	}

	return result, nil
}

// RunCancellationTest tests stream cancellation behavior
func (r *StressTestRunner) RunCancellationTest(ctx context.Context, provider Provider, request types.ChatRequest) (*CancellationTestResult, error) {
	result := &CancellationTestResult{
		Tests: make([]CancellationTest, 0),
	}

	// Test different cancellation timings
	cancellationDelays := []time.Duration{
		100 * time.Millisecond, // Very early cancellation
		500 * time.Millisecond, // Early cancellation
		1 * time.Second,        // Mid-stream cancellation
		2 * time.Second,        // Late cancellation
	}

	for i, delay := range cancellationDelays {
		test := CancellationTest{
			Name:              fmt.Sprintf("cancel_after_%v", delay),
			CancellationDelay: delay,
		}

		// Create streaming request
		req := request
		req.Stream = true
		req.Metadata.RequestID = fmt.Sprintf("cancel-test-%d", i)

		testCtx, cancel := context.WithCancel(ctx)
		startTime := time.Now()

		stream, err := provider.Stream(testCtx, req)
		if err != nil {
			test.Error = err.Error()
			result.Tests = append(result.Tests, test)
			cancel()
			continue
		}

		// Schedule cancellation
		go func() {
			time.Sleep(delay)
			cancel()
		}()

		// Consume events until cancellation or completion
		var tokenCount int
		var lastEventTime time.Time

		for event := range stream.Events() {
			lastEventTime = time.Now()
			switch event.Type {
			case types.EventTypeToken:
				tokenCount++
			case types.EventTypeDone:
				test.CompletedNormally = true
				goto testComplete
			case types.EventTypeError:
				test.Error = fmt.Sprintf("Stream error: %v", event.Data)
				goto testComplete
			}
		}

	testComplete:
		stream.Close()
		test.Duration = time.Since(startTime)
		test.TokensReceived = tokenCount
		test.CancelledProperly = !test.CompletedNormally && test.Error == ""

		if !lastEventTime.IsZero() {
			test.LastEventTime = lastEventTime.Sub(startTime)
		}

		result.Tests = append(result.Tests, test)
		result.TotalTests++

		if test.CancelledProperly {
			result.SuccessfulCancellations++
		}
	}

	return result, nil
}

// RunBackpressureTest tests backpressure handling
func (r *StressTestRunner) RunBackpressureTest(ctx context.Context, provider Provider, request types.ChatRequest) (*BackpressureTestResult, error) {
	result := &BackpressureTestResult{}

	// Create a streaming request that generates many tokens
	req := request
	req.Stream = true
	req.Messages = []types.Message{
		{
			Role: types.RoleUser,
			Content: []types.Content{
				{Type: types.ContentTypeText, Data: "Generate a very long story with at least 1000 words about space exploration, technology, and the future of humanity."},
			},
		},
	}
	req.MaxTokens = 2000
	req.Metadata.RequestID = "backpressure-test"

	startTime := time.Now()
	stream, err := provider.Stream(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create stream: %w", err)
	}
	defer stream.Close()

	// Simulate slow consumer by adding delays
	var tokenCount int
	var overflowEvents int
	var maxBufferDepth int
	var eventTimes []time.Time

	slowConsumerDelay := 50 * time.Millisecond // Simulate slow processing

	for event := range stream.Events() {
		eventTimes = append(eventTimes, time.Now())

		switch event.Type {
		case types.EventTypeToken:
			tokenCount++
			// Simulate slow consumer
			time.Sleep(slowConsumerDelay)

		case types.EventTypeError:
			if errorEvent, ok := event.Data.(types.ErrorEvent); ok {
				if errorEvent.Code == "stream_overflow" {
					overflowEvents++
				}
			}

		case types.EventTypeDone:
			goto backpressureComplete

		case types.EventTypeHeartbeat:
			// Ignore heartbeats for this test
		}

		// Estimate buffer depth based on event timing
		if len(eventTimes) > 1 {
			timeDiff := eventTimes[len(eventTimes)-1].Sub(eventTimes[len(eventTimes)-2])
			if timeDiff < slowConsumerDelay/2 {
				// Events are coming faster than we can process
				estimatedDepth := int(slowConsumerDelay / timeDiff)
				if estimatedDepth > maxBufferDepth {
					maxBufferDepth = estimatedDepth
				}
			}
		}
	}

backpressureComplete:
	result.Duration = time.Since(startTime)
	result.TokensReceived = tokenCount
	result.OverflowEvents = overflowEvents
	result.MaxBufferDepth = maxBufferDepth
	result.HandledBackpressure = overflowEvents > 0 // Provider handled backpressure if overflow events were sent

	// Calculate event rate
	if len(eventTimes) > 1 && result.Duration > 0 {
		result.EventsPerSecond = float64(len(eventTimes)) / result.Duration.Seconds()
	}

	return result, nil
}

// executeRequest executes a single request (streaming or non-streaming)
func (r *StressTestRunner) executeRequest(ctx context.Context, provider Provider, request types.ChatRequest) error {
	if request.Stream {
		stream, err := provider.Stream(ctx, request)
		if err != nil {
			return err
		}
		defer stream.Close()

		// Consume all events
		for event := range stream.Events() {
			if event.Type == types.EventTypeError {
				if errorEvent, ok := event.Data.(types.ErrorEvent); ok {
					return types.NewAPIError(types.ErrorCode(errorEvent.Code), errorEvent.Message)
				}
			}
		}
		return nil
	} else {
		_, err := provider.Chat(ctx, request)
		return err
	}
}

// CancellationTestResult holds results of cancellation testing
type CancellationTestResult struct {
	TotalTests              int                `json:"total_tests"`
	SuccessfulCancellations int                `json:"successful_cancellations"`
	Tests                   []CancellationTest `json:"tests"`
}

// CancellationTest represents a single cancellation test
type CancellationTest struct {
	Name              string        `json:"name"`
	CancellationDelay time.Duration `json:"cancellation_delay"`
	Duration          time.Duration `json:"duration"`
	TokensReceived    int           `json:"tokens_received"`
	LastEventTime     time.Duration `json:"last_event_time"`
	CompletedNormally bool          `json:"completed_normally"`
	CancelledProperly bool          `json:"cancelled_properly"`
	Error             string        `json:"error,omitempty"`
}

// BackpressureTestResult holds results of backpressure testing
type BackpressureTestResult struct {
	Duration            time.Duration `json:"duration"`
	TokensReceived      int           `json:"tokens_received"`
	OverflowEvents      int           `json:"overflow_events"`
	MaxBufferDepth      int           `json:"max_buffer_depth"`
	EventsPerSecond     float64       `json:"events_per_second"`
	HandledBackpressure bool          `json:"handled_backpressure"`
}

// Helper functions for statistics calculation

func calculateAverage(latencies []time.Duration) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	var total time.Duration
	for _, latency := range latencies {
		total += latency
	}
	return total / time.Duration(len(latencies))
}

func calculatePercentile(latencies []time.Duration, percentile int) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	// Simple percentile calculation (would use sort in production)
	sorted := make([]time.Duration, len(latencies))
	copy(sorted, latencies)

	// Bubble sort for simplicity (would use sort.Slice in production)
	for i := 0; i < len(sorted); i++ {
		for j := 0; j < len(sorted)-1-i; j++ {
			if sorted[j] > sorted[j+1] {
				sorted[j], sorted[j+1] = sorted[j+1], sorted[j]
			}
		}
	}

	index := (percentile * len(sorted)) / 100
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func calculateMax(latencies []time.Duration) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	max := latencies[0]
	for _, latency := range latencies[1:] {
		if latency > max {
			max = latency
		}
	}
	return max
}

func calculateMin(latencies []time.Duration) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	min := latencies[0]
	for _, latency := range latencies[1:] {
		if latency < min {
			min = latency
		}
	}
	return min
}
