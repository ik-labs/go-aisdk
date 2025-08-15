package provider

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// BenchmarkSuite provides comprehensive performance benchmarking
type BenchmarkSuite struct {
	provider Provider
	config   BenchmarkConfig
}

// BenchmarkConfig holds benchmark configuration
type BenchmarkConfig struct {
	WarmupRequests    int           `json:"warmup_requests"`
	BenchmarkTime     time.Duration `json:"benchmark_time"`
	ConcurrencyLevels []int         `json:"concurrency_levels"`
	RequestSizes      []int         `json:"request_sizes"`
	EnableMemProfile  bool          `json:"enable_mem_profile"`
	EnableCPUProfile  bool          `json:"enable_cpu_profile"`
}

// DefaultBenchmarkConfig returns default benchmark configuration
func DefaultBenchmarkConfig() BenchmarkConfig {
	return BenchmarkConfig{
		WarmupRequests:    10,
		BenchmarkTime:     30 * time.Second,
		ConcurrencyLevels: []int{1, 5, 10, 20, 50},
		RequestSizes:      []int{100, 500, 1000, 2000}, // Token counts
		EnableMemProfile:  true,
		EnableCPUProfile:  true,
	}
}

// NewBenchmarkSuite creates a new benchmark suite
func NewBenchmarkSuite(provider Provider, config BenchmarkConfig) *BenchmarkSuite {
	return &BenchmarkSuite{
		provider: provider,
		config:   config,
	}
}

// BenchmarkResult holds benchmark results
type BenchmarkResult struct {
	Name               string           `json:"name"`
	Concurrency        int              `json:"concurrency"`
	RequestSize        int              `json:"request_size"`
	Duration           time.Duration    `json:"duration"`
	TotalRequests      int64            `json:"total_requests"`
	SuccessfulRequests int64            `json:"successful_requests"`
	FailedRequests     int64            `json:"failed_requests"`
	RequestsPerSecond  float64          `json:"requests_per_second"`
	AvgLatency         time.Duration    `json:"avg_latency"`
	P50Latency         time.Duration    `json:"p50_latency"`
	P95Latency         time.Duration    `json:"p95_latency"`
	P99Latency         time.Duration    `json:"p99_latency"`
	MinLatency         time.Duration    `json:"min_latency"`
	MaxLatency         time.Duration    `json:"max_latency"`
	AvgTokensPerSec    float64          `json:"avg_tokens_per_sec"`
	TotalTokens        int64            `json:"total_tokens"`
	TotalCostUSD       float64          `json:"total_cost_usd"`
	MemoryStats        MemoryStats      `json:"memory_stats"`
	ErrorsByType       map[string]int64 `json:"errors_by_type"`
}

// MemoryStats holds memory usage statistics
type MemoryStats struct {
	AllocMB      float64 `json:"alloc_mb"`
	TotalAllocMB float64 `json:"total_alloc_mb"`
	SysMB        float64 `json:"sys_mb"`
	NumGC        uint32  `json:"num_gc"`
	GCPauseMS    float64 `json:"gc_pause_ms"`
}

// RunBenchmarks runs all performance benchmarks
func (bs *BenchmarkSuite) RunBenchmarks(ctx context.Context) ([]BenchmarkResult, error) {
	var results []BenchmarkResult

	// Warmup
	if err := bs.warmup(ctx); err != nil {
		return nil, fmt.Errorf("warmup failed: %w", err)
	}

	// Run benchmarks for different concurrency levels
	for _, concurrency := range bs.config.ConcurrencyLevels {
		for _, requestSize := range bs.config.RequestSizes {
			result, err := bs.runConcurrencyBenchmark(ctx, concurrency, requestSize)
			if err != nil {
				fmt.Printf("Benchmark failed for concurrency=%d, size=%d: %v\n", concurrency, requestSize, err)
				continue
			}
			results = append(results, result)
		}
	}

	return results, nil
}

// warmup performs warmup requests to stabilize performance
func (bs *BenchmarkSuite) warmup(ctx context.Context) error {
	fmt.Printf("Warming up with %d requests...\n", bs.config.WarmupRequests)

	request := bs.createTestRequest(100) // Small request for warmup

	for i := 0; i < bs.config.WarmupRequests; i++ {
		_, err := bs.provider.Chat(ctx, request)
		if err != nil {
			return fmt.Errorf("warmup request %d failed: %w", i+1, err)
		}
	}

	// Force GC to clean up warmup allocations
	runtime.GC()
	time.Sleep(100 * time.Millisecond)

	return nil
}

// runConcurrencyBenchmark runs a benchmark with specific concurrency and request size
func (bs *BenchmarkSuite) runConcurrencyBenchmark(ctx context.Context, concurrency, requestSize int) (BenchmarkResult, error) {
	result := BenchmarkResult{
		Name:         fmt.Sprintf("Concurrency_%d_Size_%d", concurrency, requestSize),
		Concurrency:  concurrency,
		RequestSize:  requestSize,
		ErrorsByType: make(map[string]int64),
	}

	// Collect memory stats before
	var memBefore runtime.MemStats
	runtime.ReadMemStats(&memBefore)

	// Create test request
	request := bs.createTestRequest(requestSize)

	// Benchmark variables
	var totalRequests int64
	var successfulRequests int64
	var failedRequests int64
	var totalTokens int64
	var totalCost float64
	var latencies []time.Duration
	var latencyMutex sync.Mutex

	// Start benchmark
	startTime := time.Now()
	endTime := startTime.Add(bs.config.BenchmarkTime)

	// Worker goroutines
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, concurrency)

	// Request loop
	for time.Now().Before(endTime) {
		select {
		case semaphore <- struct{}{}:
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-semaphore }()

				reqStart := time.Now()
				atomic.AddInt64(&totalRequests, 1)

				// Create unique request
				req := request
				req.Metadata.RequestID = fmt.Sprintf("bench-%d", time.Now().UnixNano())

				response, err := bs.provider.Chat(ctx, req)
				latency := time.Since(reqStart)

				latencyMutex.Lock()
				latencies = append(latencies, latency)
				latencyMutex.Unlock()

				if err != nil {
					atomic.AddInt64(&failedRequests, 1)
					if apiErr, ok := err.(*types.APIError); ok {
						latencyMutex.Lock()
						result.ErrorsByType[string(apiErr.Code)]++
						latencyMutex.Unlock()
					} else {
						latencyMutex.Lock()
						result.ErrorsByType["unknown"]++
						latencyMutex.Unlock()
					}
				} else {
					atomic.AddInt64(&successfulRequests, 1)
					atomic.AddInt64(&totalTokens, int64(response.Usage.TotalTokens))

					// Atomic float64 addition (simplified)
					latencyMutex.Lock()
					totalCost += response.Cost.USD
					latencyMutex.Unlock()
				}
			}()
		case <-ctx.Done():
			goto benchmarkComplete
		default:
			// Semaphore full, wait a bit
			time.Sleep(time.Millisecond)
		}
	}

benchmarkComplete:
	wg.Wait()
	actualDuration := time.Since(startTime)

	// Collect memory stats after
	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)

	// Calculate results
	result.Duration = actualDuration
	result.TotalRequests = totalRequests
	result.SuccessfulRequests = successfulRequests
	result.FailedRequests = failedRequests
	result.TotalTokens = totalTokens
	result.TotalCostUSD = totalCost

	if actualDuration > 0 {
		result.RequestsPerSecond = float64(totalRequests) / actualDuration.Seconds()
		if totalTokens > 0 {
			result.AvgTokensPerSec = float64(totalTokens) / actualDuration.Seconds()
		}
	}

	// Calculate latency statistics
	if len(latencies) > 0 {
		sortDurations(latencies)
		result.AvgLatency = calculateAverageLatency(latencies)
		result.P50Latency = calculatePercentileDuration(latencies, 50)
		result.P95Latency = calculatePercentileDuration(latencies, 95)
		result.P99Latency = calculatePercentileDuration(latencies, 99)
		result.MinLatency = latencies[0]
		result.MaxLatency = latencies[len(latencies)-1]
	}

	// Memory statistics
	result.MemoryStats = MemoryStats{
		AllocMB:      float64(memAfter.Alloc) / 1024 / 1024,
		TotalAllocMB: float64(memAfter.TotalAlloc) / 1024 / 1024,
		SysMB:        float64(memAfter.Sys) / 1024 / 1024,
		NumGC:        memAfter.NumGC - memBefore.NumGC,
	}

	if result.MemoryStats.NumGC > 0 {
		// Calculate average GC pause
		totalPause := time.Duration(0)
		for i := memBefore.NumGC; i < memAfter.NumGC; i++ {
			totalPause += time.Duration(memAfter.PauseNs[i%256])
		}
		result.MemoryStats.GCPauseMS = float64(totalPause) / float64(result.MemoryStats.NumGC) / 1e6
	}

	return result, nil
}

// createTestRequest creates a test request with specified token size
func (bs *BenchmarkSuite) createTestRequest(targetTokens int) types.ChatRequest {
	// Estimate content length (rough approximation: 1 token ≈ 4 characters)
	contentLength := targetTokens * 4
	content := generateTestContent(contentLength)

	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: content},
				},
			},
		},
		Model:     "default",
		MaxTokens: targetTokens,
		Metadata: types.RequestMetadata{
			RequestID: "benchmark-request",
		},
	}
}

// generateTestContent generates test content of specified length
func generateTestContent(length int) string {
	baseText := "This is a test message for performance benchmarking. It contains various words and phrases to simulate realistic content. "

	content := ""
	for len(content) < length {
		content += baseText
	}

	return content[:length]
}

// calculateAverageLatency calculates average latency
func calculateAverageLatency(latencies []time.Duration) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	total := time.Duration(0)
	for _, latency := range latencies {
		total += latency
	}

	return total / time.Duration(len(latencies))
}
