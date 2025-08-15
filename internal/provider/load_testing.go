package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// LoadTester provides comprehensive load testing capabilities
type LoadTester struct {
	config LoadTestConfig
}

// LoadTestConfig holds load testing configuration
type LoadTestConfig struct {
	Duration            time.Duration `json:"duration"`
	RampUpTime          time.Duration `json:"ramp_up_time"`
	MaxConcurrency      int           `json:"max_concurrency"`
	RequestsPerSecond   int           `json:"requests_per_second"`
	EnableProfiling     bool          `json:"enable_profiling"`
	ProfileDir          string        `json:"profile_dir"`
	MemoryThresholdMB   int           `json:"memory_threshold_mb"`
	CPUThresholdPercent float64       `json:"cpu_threshold_percent"`
}

// DefaultLoadTestConfig returns default load testing configuration
func DefaultLoadTestConfig() LoadTestConfig {
	return LoadTestConfig{
		Duration:            5 * time.Minute,
		RampUpTime:          30 * time.Second,
		MaxConcurrency:      100,
		RequestsPerSecond:   50,
		EnableProfiling:     true,
		ProfileDir:          "./profiles",
		MemoryThresholdMB:   500,
		CPUThresholdPercent: 80.0,
	}
}

// NewLoadTester creates a new load tester
func NewLoadTester(config LoadTestConfig) *LoadTester {
	return &LoadTester{config: config}
}

// LoadTestResult represents the result of load testing
type LoadTestResult struct {
	TestName            string               `json:"test_name"`
	Duration            time.Duration        `json:"duration"`
	TotalRequests       int64                `json:"total_requests"`
	SuccessfulRequests  int64                `json:"successful_requests"`
	FailedRequests      int64                `json:"failed_requests"`
	RequestsPerSecond   float64              `json:"requests_per_second"`
	AverageLatency      time.Duration        `json:"average_latency"`
	P50Latency          time.Duration        `json:"p50_latency"`
	P95Latency          time.Duration        `json:"p95_latency"`
	P99Latency          time.Duration        `json:"p99_latency"`
	MaxLatency          time.Duration        `json:"max_latency"`
	MinLatency          time.Duration        `json:"min_latency"`
	ErrorsByType        map[string]int64     `json:"errors_by_type"`
	ResourceUsage       ResourceUsageReport  `json:"resource_usage"`
	PerformanceProfile  PerformanceProfile   `json:"performance_profile"`
	ThresholdViolations []ThresholdViolation `json:"threshold_violations"`
	Passed              bool                 `json:"passed"`
}

// ResourceUsageReport represents resource usage during load testing
type ResourceUsageReport struct {
	PeakMemoryMB      float64       `json:"peak_memory_mb"`
	AverageMemoryMB   float64       `json:"average_memory_mb"`
	PeakGoroutines    int           `json:"peak_goroutines"`
	AverageGoroutines int           `json:"average_goroutines"`
	GCCount           uint32        `json:"gc_count"`
	GCPauseTotal      time.Duration `json:"gc_pause_total"`
	CPUUsagePercent   float64       `json:"cpu_usage_percent"`
}

// PerformanceProfile represents performance profiling data
type PerformanceProfile struct {
	CPUProfilePath       string `json:"cpu_profile_path,omitempty"`
	MemProfilePath       string `json:"mem_profile_path,omitempty"`
	BlockProfilePath     string `json:"block_profile_path,omitempty"`
	MutexProfilePath     string `json:"mutex_profile_path,omitempty"`
	GoroutineProfilePath string `json:"goroutine_profile_path,omitempty"`
}

// ThresholdViolation represents a performance threshold violation
type ThresholdViolation struct {
	Metric      string    `json:"metric"`
	Threshold   string    `json:"threshold"`
	ActualValue string    `json:"actual_value"`
	Timestamp   time.Time `json:"timestamp"`
	Severity    string    `json:"severity"`
}

// RunLoadTest runs a comprehensive load test
func (lt *LoadTester) RunLoadTest(ctx context.Context, provider Provider) (*LoadTestResult, error) {
	result := &LoadTestResult{
		TestName:            "comprehensive_load_test",
		ErrorsByType:        make(map[string]int64),
		ThresholdViolations: make([]ThresholdViolation, 0),
	}

	// Ensure profile directory exists
	if lt.config.EnableProfiling {
		if err := os.MkdirAll(lt.config.ProfileDir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create profile directory: %w", err)
		}
	}

	// Start profiling
	if lt.config.EnableProfiling {
		if err := lt.startProfiling(result); err != nil {
			fmt.Printf("Warning: failed to start profiling: %v\n", err)
		}
		defer lt.stopProfiling(result)
	}

	// Start resource monitoring
	resourceDone := make(chan bool)
	go lt.monitorResources(ctx, result, resourceDone)

	// Run the load test
	startTime := time.Now()
	err := lt.executeLoadTest(ctx, provider, result)
	result.Duration = time.Since(startTime)

	// Stop resource monitoring
	close(resourceDone)

	// Calculate final metrics
	if result.Duration > 0 {
		result.RequestsPerSecond = float64(result.TotalRequests) / result.Duration.Seconds()
	}

	// Check thresholds
	lt.checkThresholds(result)

	// Determine if test passed
	result.Passed = len(result.ThresholdViolations) == 0 && result.FailedRequests < result.TotalRequests/10 // Allow up to 10% failures

	return result, err
}

// executeLoadTest executes the actual load test
func (lt *LoadTester) executeLoadTest(ctx context.Context, provider Provider, result *LoadTestResult) error {
	// Create test context with timeout
	testCtx, cancel := context.WithTimeout(ctx, lt.config.Duration)
	defer cancel()

	// Shared counters
	var totalRequests int64
	var successfulRequests int64
	var failedRequests int64
	var latencies []time.Duration
	var latencyMutex sync.Mutex

	// Ramp up workers gradually
	workerChan := make(chan struct{}, lt.config.MaxConcurrency)
	var wg sync.WaitGroup

	// Calculate ramp-up rate
	rampUpInterval := lt.config.RampUpTime / time.Duration(lt.config.MaxConcurrency)

	// Start workers with ramp-up
	go func() {
		for i := 0; i < lt.config.MaxConcurrency; i++ {
			select {
			case <-testCtx.Done():
				return
			case workerChan <- struct{}{}:
				wg.Add(1)
				go lt.loadTestWorker(testCtx, provider, &wg, workerChan, &totalRequests, &successfulRequests, &failedRequests, &latencies, &latencyMutex, result)

				// Ramp up delay
				if i < lt.config.MaxConcurrency-1 {
					time.Sleep(rampUpInterval)
				}
			}
		}
	}()

	// Wait for all workers to complete
	wg.Wait()

	// Calculate latency statistics
	latencyMutex.Lock()
	if len(latencies) > 0 {
		sortDurations(latencies)
		result.AverageLatency = calculateAverageLatency(latencies)
		result.P50Latency = calculatePercentileDuration(latencies, 50)
		result.P95Latency = calculatePercentileDuration(latencies, 95)
		result.P99Latency = calculatePercentileDuration(latencies, 99)
		result.MinLatency = latencies[0]
		result.MaxLatency = latencies[len(latencies)-1]
	}
	latencyMutex.Unlock()

	result.TotalRequests = atomic.LoadInt64(&totalRequests)
	result.SuccessfulRequests = atomic.LoadInt64(&successfulRequests)
	result.FailedRequests = atomic.LoadInt64(&failedRequests)

	return nil
}

// loadTestWorker runs load test operations for a single worker
func (lt *LoadTester) loadTestWorker(ctx context.Context, provider Provider, wg *sync.WaitGroup, workerChan chan struct{}, totalRequests, successfulRequests, failedRequests *int64, latencies *[]time.Duration, latencyMutex *sync.Mutex, result *LoadTestResult) {
	defer wg.Done()
	defer func() { <-workerChan }()

	// Calculate request interval based on desired RPS
	requestInterval := time.Duration(float64(time.Second) / float64(lt.config.RequestsPerSecond) * float64(lt.config.MaxConcurrency))
	ticker := time.NewTicker(requestInterval)
	defer ticker.Stop()

	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Load test message"},
				},
			},
		},
		Model: "test-model",
		Metadata: types.RequestMetadata{
			RequestID: "load-test",
		},
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			atomic.AddInt64(totalRequests, 1)

			// Add unique identifier
			request.Metadata.RequestID = fmt.Sprintf("load-test-%d", time.Now().UnixNano())

			// Execute request
			startTime := time.Now()
			_, err := provider.Chat(ctx, request)
			latency := time.Since(startTime)

			// Record latency
			latencyMutex.Lock()
			*latencies = append(*latencies, latency)
			latencyMutex.Unlock()

			if err != nil {
				atomic.AddInt64(failedRequests, 1)

				// Record error type
				latencyMutex.Lock()
				if apiErr, ok := err.(*types.APIError); ok {
					result.ErrorsByType[string(apiErr.Code)]++
				} else {
					result.ErrorsByType["unknown"]++
				}
				latencyMutex.Unlock()
			} else {
				atomic.AddInt64(successfulRequests, 1)
			}
		}
	}
}

// monitorResources monitors resource usage during the test
func (lt *LoadTester) monitorResources(ctx context.Context, result *LoadTestResult, done chan bool) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var memSamples []float64
	var goroutineSamples []int
	var initialMem runtime.MemStats
	runtime.ReadMemStats(&initialMem)

	for {
		select {
		case <-ticker.C:
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)

			memMB := float64(mem.Alloc) / 1024 / 1024
			goroutines := runtime.NumGoroutine()

			memSamples = append(memSamples, memMB)
			goroutineSamples = append(goroutineSamples, goroutines)

			// Update peak values
			if memMB > result.ResourceUsage.PeakMemoryMB {
				result.ResourceUsage.PeakMemoryMB = memMB
			}
			if goroutines > result.ResourceUsage.PeakGoroutines {
				result.ResourceUsage.PeakGoroutines = goroutines
			}

			// Check memory threshold
			if memMB > float64(lt.config.MemoryThresholdMB) {
				result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
					Metric:      "memory_usage",
					Threshold:   fmt.Sprintf("%d MB", lt.config.MemoryThresholdMB),
					ActualValue: fmt.Sprintf("%.2f MB", memMB),
					Timestamp:   time.Now(),
					Severity:    "high",
				})
			}

		case <-done:
			// Calculate averages
			if len(memSamples) > 0 {
				var totalMem float64
				for _, mem := range memSamples {
					totalMem += mem
				}
				result.ResourceUsage.AverageMemoryMB = totalMem / float64(len(memSamples))
			}

			if len(goroutineSamples) > 0 {
				var totalGoroutines int
				for _, g := range goroutineSamples {
					totalGoroutines += g
				}
				result.ResourceUsage.AverageGoroutines = totalGoroutines / len(goroutineSamples)
			}

			// Final memory stats
			var finalMem runtime.MemStats
			runtime.ReadMemStats(&finalMem)
			result.ResourceUsage.GCCount = finalMem.NumGC - initialMem.NumGC
			result.ResourceUsage.GCPauseTotal = time.Duration(finalMem.PauseTotalNs - initialMem.PauseTotalNs)

			return
		case <-ctx.Done():
			return
		}
	}
}

// startProfiling starts performance profiling
func (lt *LoadTester) startProfiling(result *LoadTestResult) error {
	timestamp := time.Now().Format("20060102_150405")

	// CPU profiling
	cpuFile := filepath.Join(lt.config.ProfileDir, fmt.Sprintf("cpu_profile_%s.prof", timestamp))
	f, err := os.Create(cpuFile)
	if err != nil {
		return fmt.Errorf("failed to create CPU profile: %w", err)
	}

	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		return fmt.Errorf("failed to start CPU profile: %w", err)
	}

	result.PerformanceProfile.CPUProfilePath = cpuFile

	// Enable mutex and block profiling
	runtime.SetMutexProfileFraction(1)
	runtime.SetBlockProfileRate(1)

	return nil
}

// stopProfiling stops performance profiling and saves profiles
func (lt *LoadTester) stopProfiling(result *LoadTestResult) {
	// Stop CPU profiling
	pprof.StopCPUProfile()

	timestamp := time.Now().Format("20060102_150405")

	// Memory profile
	memFile := filepath.Join(lt.config.ProfileDir, fmt.Sprintf("mem_profile_%s.prof", timestamp))
	f, err := os.Create(memFile)
	if err == nil {
		runtime.GC() // Force GC before memory profile
		if err := pprof.WriteHeapProfile(f); err == nil {
			result.PerformanceProfile.MemProfilePath = memFile
		}
		f.Close()
	}

	// Goroutine profile
	goroutineFile := filepath.Join(lt.config.ProfileDir, fmt.Sprintf("goroutine_profile_%s.prof", timestamp))
	f, err = os.Create(goroutineFile)
	if err == nil {
		if err := pprof.Lookup("goroutine").WriteTo(f, 0); err == nil {
			result.PerformanceProfile.GoroutineProfilePath = goroutineFile
		}
		f.Close()
	}

	// Block profile
	blockFile := filepath.Join(lt.config.ProfileDir, fmt.Sprintf("block_profile_%s.prof", timestamp))
	f, err = os.Create(blockFile)
	if err == nil {
		if err := pprof.Lookup("block").WriteTo(f, 0); err == nil {
			result.PerformanceProfile.BlockProfilePath = blockFile
		}
		f.Close()
	}

	// Mutex profile
	mutexFile := filepath.Join(lt.config.ProfileDir, fmt.Sprintf("mutex_profile_%s.prof", timestamp))
	f, err = os.Create(mutexFile)
	if err == nil {
		if err := pprof.Lookup("mutex").WriteTo(f, 0); err == nil {
			result.PerformanceProfile.MutexProfilePath = mutexFile
		}
		f.Close()
	}
}

// checkThresholds checks performance thresholds
func (lt *LoadTester) checkThresholds(result *LoadTestResult) {
	// Check latency thresholds
	if result.P95Latency > 2*time.Second {
		result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
			Metric:      "p95_latency",
			Threshold:   "2s",
			ActualValue: result.P95Latency.String(),
			Timestamp:   time.Now(),
			Severity:    "medium",
		})
	}

	if result.P99Latency > 5*time.Second {
		result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
			Metric:      "p99_latency",
			Threshold:   "5s",
			ActualValue: result.P99Latency.String(),
			Timestamp:   time.Now(),
			Severity:    "high",
		})
	}

	// Check error rate threshold
	if result.TotalRequests > 0 {
		errorRate := float64(result.FailedRequests) / float64(result.TotalRequests)
		if errorRate > 0.05 { // 5% error rate threshold
			result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
				Metric:      "error_rate",
				Threshold:   "5%",
				ActualValue: fmt.Sprintf("%.2f%%", errorRate*100),
				Timestamp:   time.Now(),
				Severity:    "high",
			})
		}
	}

	// Check throughput threshold
	minThroughput := float64(lt.config.RequestsPerSecond) * 0.8 // 80% of target
	if result.RequestsPerSecond < minThroughput {
		result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
			Metric:      "throughput",
			Threshold:   fmt.Sprintf("%.2f RPS", minThroughput),
			ActualValue: fmt.Sprintf("%.2f RPS", result.RequestsPerSecond),
			Timestamp:   time.Now(),
			Severity:    "medium",
		})
	}
}

// RunStressTest runs a stress test to find breaking points
func (lt *LoadTester) RunStressTest(ctx context.Context, provider Provider) (*LoadTestResult, error) {
	// Stress test gradually increases load until system breaks
	result := &LoadTestResult{
		TestName:            "stress_test",
		ErrorsByType:        make(map[string]int64),
		ThresholdViolations: make([]ThresholdViolation, 0),
	}

	startTime := time.Now()

	// Start with low concurrency and gradually increase
	maxConcurrency := 1
	stressInterval := 30 * time.Second
	maxStressConcurrency := lt.config.MaxConcurrency * 2 // Go beyond normal limits

	for concurrency := 1; concurrency <= maxStressConcurrency; concurrency *= 2 {
		fmt.Printf("Stress testing with %d concurrent workers...\n", concurrency)

		// Create temporary config for this stress level
		stressConfig := lt.config
		stressConfig.MaxConcurrency = concurrency
		stressConfig.Duration = stressInterval

		stressTester := NewLoadTester(stressConfig)
		stressResult, err := stressTester.RunLoadTest(ctx, provider)
		if err != nil {
			fmt.Printf("Stress test failed at concurrency %d: %v\n", concurrency, err)
			break
		}

		// Check if system is breaking down
		errorRate := float64(stressResult.FailedRequests) / float64(stressResult.TotalRequests)
		if errorRate > 0.5 || stressResult.P95Latency > 10*time.Second {
			fmt.Printf("System breaking point reached at concurrency %d\n", concurrency)
			maxConcurrency = concurrency
			break
		}

		maxConcurrency = concurrency

		// Aggregate results
		result.TotalRequests += stressResult.TotalRequests
		result.SuccessfulRequests += stressResult.SuccessfulRequests
		result.FailedRequests += stressResult.FailedRequests

		// Update peak values
		if stressResult.ResourceUsage.PeakMemoryMB > result.ResourceUsage.PeakMemoryMB {
			result.ResourceUsage.PeakMemoryMB = stressResult.ResourceUsage.PeakMemoryMB
		}
		if stressResult.ResourceUsage.PeakGoroutines > result.ResourceUsage.PeakGoroutines {
			result.ResourceUsage.PeakGoroutines = stressResult.ResourceUsage.PeakGoroutines
		}

		// Merge error types
		for errorType, count := range stressResult.ErrorsByType {
			result.ErrorsByType[errorType] += count
		}
	}

	result.Duration = time.Since(startTime)
	if result.Duration > 0 {
		result.RequestsPerSecond = float64(result.TotalRequests) / result.Duration.Seconds()
	}

	// Add stress test specific metrics
	result.ThresholdViolations = append(result.ThresholdViolations, ThresholdViolation{
		Metric:      "max_concurrency",
		Threshold:   fmt.Sprintf("%d", lt.config.MaxConcurrency),
		ActualValue: fmt.Sprintf("%d", maxConcurrency),
		Timestamp:   time.Now(),
		Severity:    "info",
	})

	result.Passed = maxConcurrency >= lt.config.MaxConcurrency

	return result, nil
}
