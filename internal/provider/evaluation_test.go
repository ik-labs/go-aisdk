package provider

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// TestEvaluationHarness tests the evaluation harness functionality
func TestEvaluationHarness(t *testing.T) {
	// Create temporary directories
	tempDir := t.TempDir()
	goldenDir := t.TempDir()

	config := DefaultEvaluationConfig()
	config.OutputDir = tempDir
	config.GoldenOutputsDir = goldenDir
	config.EnableProfiling = false // Disable for tests
	config.ConcurrentTests = 2
	config.Timeout = 10 * time.Second

	harness := NewEvaluationHarness(config)
	assert.NotNil(t, harness)

	// Create test provider
	provider := NewTestMockProvider("eval-test-provider", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	// Create test suite
	suite := EvaluationSuite{
		Name:        "Test Evaluation Suite",
		Version:     "1.0",
		Description: "Test suite for evaluation harness",
		Tests: []EvaluationTest{
			{
				Name:        "basic_evaluation",
				Description: "Basic evaluation test",
				Prompt:      "Say hello",
				Model:       "test-model",
				Expected: ExpectedOutput{
					MinTokens:     1,
					MaxTokens:     50,
					MaxCostUSD:    0.01,
					RequiredWords: []string{"hello"},
				},
				Tolerances: Tolerances{
					TokenCountPercent: 50.0,
					CostPercent:       100.0,
					LatencyPercent:    200.0,
					MaxLatency:        5 * time.Second,
					ContentSimilarity: 0.7,
				},
				Budget: BudgetLimits{
					MaxCostUSD: 0.01,
					MaxLatency: 5 * time.Second,
					MaxRetries: 3,
				},
				Tags: []string{"basic", "test"},
			},
			{
				Name:        "content_validation",
				Description: "Test content validation",
				Prompt:      "Write a short story about robots",
				Model:       "test-model",
				Expected: ExpectedOutput{
					MinTokens:      10,
					MaxTokens:      100,
					MaxCostUSD:     0.02,
					RequiredWords:  []string{"robot"},
					ForbiddenWords: []string{"human"}, // Mock provider won't include this
				},
				Tolerances: Tolerances{
					TokenCountPercent: 100.0,
					CostPercent:       200.0,
					LatencyPercent:    300.0,
					MaxLatency:        10 * time.Second,
				},
				Budget: BudgetLimits{
					MaxCostUSD: 0.02,
					MaxLatency: 10 * time.Second,
				},
				Tags: []string{"content", "validation"},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Run("RunEvaluation", func(t *testing.T) {
		report, err := harness.RunEvaluation(ctx, provider, suite)
		require.NoError(t, err)
		require.NotNil(t, report)

		// Validate report structure
		assert.Equal(t, "Test Evaluation Suite", report.Suite.Name)
		assert.Equal(t, "eval-test-provider", report.Provider)
		assert.Len(t, report.Results, 2)
		assert.Greater(t, report.Duration, time.Duration(0))

		// Validate summary
		assert.Equal(t, 2, report.Summary.TotalTests)
		assert.GreaterOrEqual(t, report.Summary.PassedTests, 0)
		assert.GreaterOrEqual(t, report.Summary.FailedTests, 0)
		assert.Equal(t, report.Summary.TotalTests, report.Summary.PassedTests+report.Summary.FailedTests)

		// Validate performance report
		assert.GreaterOrEqual(t, report.PerformanceReport.LatencyP50, time.Duration(0))
		assert.GreaterOrEqual(t, report.PerformanceReport.LatencyP95, time.Duration(0))
		assert.NotNil(t, report.PerformanceReport.TargetsMet)

		// Check that results have performance metrics
		for _, result := range report.Results {
			assert.Greater(t, result.Duration, time.Duration(0))
			assert.GreaterOrEqual(t, result.Performance.TotalLatency, time.Duration(0))
			assert.GreaterOrEqual(t, result.Performance.MemoryUsageMB, 0.0)
		}
	})

	t.Run("ValidateResult", func(t *testing.T) {
		// Create mock response
		response := &types.ChatResponse{
			Messages: []types.Message{
				{
					Role: types.RoleAssistant,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Hello world"},
					},
				},
			},
			Usage: types.Usage{
				TotalTokens: 15,
			},
			Cost: types.Cost{
				USD: 0.005,
			},
		}

		expected := ExpectedOutput{
			MinTokens:      10,
			MaxTokens:      20,
			MaxCostUSD:     0.01,
			RequiredWords:  []string{"hello"},
			ForbiddenWords: []string{"goodbye"},
		}

		tolerances := Tolerances{
			TokenCountPercent: 20.0,
			CostPercent:       50.0,
		}

		errors := harness.validateResult(response, expected, tolerances)
		assert.Empty(t, errors, "Validation should pass for valid response")

		// Test with invalid response
		invalidResponse := &types.ChatResponse{
			Messages: []types.Message{
				{
					Role: types.RoleAssistant,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Goodbye world"},
					},
				},
			},
			Usage: types.Usage{
				TotalTokens: 5, // Below minimum
			},
			Cost: types.Cost{
				USD: 0.02, // Above maximum
			},
		}

		errors = harness.validateResult(invalidResponse, expected, tolerances)
		assert.NotEmpty(t, errors, "Validation should fail for invalid response")
		assert.Contains(t, errors[0], "below minimum", "Should detect low token count")
	})

	t.Run("ContentSimilarity", func(t *testing.T) {
		// Test identical content
		similarity := harness.calculateContentSimilarity("hello world", "hello world")
		assert.Equal(t, 1.0, similarity)

		// Test completely different content
		similarity = harness.calculateContentSimilarity("hello world", "goodbye universe")
		assert.Less(t, similarity, 1.0)

		// Test partially similar content
		similarity = harness.calculateContentSimilarity("hello world test", "hello world example")
		assert.Greater(t, similarity, 0.0)
		assert.Less(t, similarity, 1.0)
	})
}

// TestBenchmarkSuite tests the benchmark suite functionality
func TestBenchmarkSuite(t *testing.T) {
	provider := NewTestMockProvider("benchmark-test-provider", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         1000,
		StreamGranularity: "token",
	})

	config := DefaultBenchmarkConfig()
	config.BenchmarkTime = 2 * time.Second // Short benchmark for tests
	config.WarmupRequests = 2
	config.ConcurrencyLevels = []int{1, 2} // Limited concurrency for tests
	config.RequestSizes = []int{50, 100}   // Small request sizes
	config.EnableMemProfile = false
	config.EnableCPUProfile = false

	suite := NewBenchmarkSuite(provider, config)
	assert.NotNil(t, suite)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Run("RunBenchmarks", func(t *testing.T) {
		results, err := suite.RunBenchmarks(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, results)

		// Should have results for each combination of concurrency and request size
		expectedResults := len(config.ConcurrencyLevels) * len(config.RequestSizes)
		assert.Len(t, results, expectedResults)

		// Validate each result
		for _, result := range results {
			assert.NotEmpty(t, result.Name)
			assert.Greater(t, result.Concurrency, 0)
			assert.Greater(t, result.RequestSize, 0)
			assert.Greater(t, result.Duration, time.Duration(0))
			assert.GreaterOrEqual(t, result.TotalRequests, int64(0))
			assert.GreaterOrEqual(t, result.SuccessfulRequests, int64(0))
			assert.GreaterOrEqual(t, result.FailedRequests, int64(0))
			assert.Equal(t, result.TotalRequests, result.SuccessfulRequests+result.FailedRequests)

			// Performance metrics should be reasonable
			if result.SuccessfulRequests > 0 {
				assert.Greater(t, result.RequestsPerSecond, 0.0)
				assert.Greater(t, result.AvgLatency, time.Duration(0))
			}

			// Memory stats should be present
			assert.GreaterOrEqual(t, result.MemoryStats.AllocMB, 0.0)
			assert.GreaterOrEqual(t, result.MemoryStats.SysMB, 0.0)
		}
	})

	t.Run("CreateTestRequest", func(t *testing.T) {
		request := suite.createTestRequest(100)
		assert.NotEmpty(t, request.Messages)
		assert.Equal(t, "default", request.Model)
		assert.Equal(t, 100, request.MaxTokens)

		// Content should be roughly proportional to target tokens
		content := request.Messages[0].Content[0].Data.(string)
		assert.Greater(t, len(content), 300) // Rough estimate: 100 tokens * 4 chars/token
	})
}

// TestPerformanceTargets tests performance target validation
func TestPerformanceTargets(t *testing.T) {
	targets := DefaultPerformanceTargets()

	assert.Equal(t, 300*time.Millisecond, targets.FirstTokenLatency)
	assert.Equal(t, 1500*time.Millisecond, targets.P95Latency)
	assert.Equal(t, 10.0, targets.Throughput)
	assert.Equal(t, 100, targets.MaxMemoryMB)
	assert.Equal(t, 50, targets.MaxGoroutines)
}

// TestEvaluationSuiteCreation tests creating evaluation suites
func TestEvaluationSuiteCreation(t *testing.T) {
	suite := EvaluationSuite{
		Name:        "Custom Suite",
		Version:     "2.0",
		Description: "Custom evaluation suite",
		Tests: []EvaluationTest{
			{
				Name:        "custom_test",
				Description: "Custom test",
				Prompt:      "Custom prompt",
				Model:       "custom-model",
				Expected: ExpectedOutput{
					MinTokens:  5,
					MaxTokens:  50,
					MaxCostUSD: 0.01,
				},
				Tolerances: Tolerances{
					TokenCountPercent: 20.0,
					CostPercent:       30.0,
					LatencyPercent:    100.0,
					MaxLatency:        5 * time.Second,
				},
				Budget: BudgetLimits{
					MaxCostUSD: 0.01,
					MaxLatency: 5 * time.Second,
				},
			},
		},
	}

	assert.Equal(t, "Custom Suite", suite.Name)
	assert.Equal(t, "2.0", suite.Version)
	assert.Len(t, suite.Tests, 1)
	assert.Equal(t, "custom_test", suite.Tests[0].Name)
}

// TestMemoryStats tests memory statistics collection
func TestMemoryStats(t *testing.T) {
	// This test validates that memory stats are collected properly
	provider := NewTestMockProvider("memory-test", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         100,
		StreamGranularity: "token",
	})

	config := DefaultBenchmarkConfig()
	config.BenchmarkTime = 1 * time.Second
	config.WarmupRequests = 1
	config.ConcurrencyLevels = []int{1}
	config.RequestSizes = []int{50}

	suite := NewBenchmarkSuite(provider, config)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	results, err := suite.RunBenchmarks(ctx)
	require.NoError(t, err)
	require.Len(t, results, 1)

	result := results[0]

	// Memory stats should be collected
	assert.GreaterOrEqual(t, result.MemoryStats.AllocMB, 0.0)
	assert.GreaterOrEqual(t, result.MemoryStats.TotalAllocMB, 0.0)
	assert.GreaterOrEqual(t, result.MemoryStats.SysMB, 0.0)
	assert.GreaterOrEqual(t, result.MemoryStats.NumGC, uint32(0))
}

// TestLatencyCalculations tests latency calculation functions
func TestLatencyCalculations(t *testing.T) {
	latencies := []time.Duration{
		100 * time.Millisecond,
		200 * time.Millisecond,
		300 * time.Millisecond,
		400 * time.Millisecond,
		500 * time.Millisecond,
	}

	// Test average calculation
	avg := calculateAverageLatency(latencies)
	assert.Equal(t, 300*time.Millisecond, avg)

	// Test percentile calculations
	sortDurations(latencies) // Should already be sorted
	p50 := calculatePercentileDuration(latencies, 50)
	p95 := calculatePercentileDuration(latencies, 95)
	p99 := calculatePercentileDuration(latencies, 99)

	assert.Equal(t, 300*time.Millisecond, p50) // Middle value
	assert.GreaterOrEqual(t, p95, p50)
	assert.GreaterOrEqual(t, p99, p95)

	// Test empty slice
	emptyAvg := calculateAverageLatency([]time.Duration{})
	assert.Equal(t, time.Duration(0), emptyAvg)

	emptyP50 := calculatePercentileDuration([]time.Duration{}, 50)
	assert.Equal(t, time.Duration(0), emptyP50)
}

// TestContentGeneration tests test content generation
func TestContentGeneration(t *testing.T) {
	// Test small content
	content := generateTestContent(100)
	assert.Len(t, content, 100)
	assert.NotEmpty(t, content)

	// Test large content
	largeContent := generateTestContent(5000)
	assert.Len(t, largeContent, 5000)
	assert.Contains(t, largeContent, "test message")

	// Test zero length
	emptyContent := generateTestContent(0)
	assert.Empty(t, emptyContent)
}

// TestWordSplitting tests word splitting functionality
func TestWordSplitting(t *testing.T) {
	// Test normal text
	words := splitWords("hello world test")
	assert.Equal(t, []string{"hello", "world", "test"}, words)

	// Test text with multiple spaces
	words = splitWords("hello   world\ttest\nmore")
	assert.Equal(t, []string{"hello", "world", "test", "more"}, words)

	// Test empty string
	words = splitWords("")
	assert.Empty(t, words)

	// Test single word
	words = splitWords("hello")
	assert.Equal(t, []string{"hello"}, words)
}

// BenchmarkEvaluationHarness benchmarks the evaluation harness performance
func BenchmarkEvaluationHarness(b *testing.B) {
	provider := NewTestMockProvider("benchmark-eval", []string{"test-model"}, Capabilities{
		Tools:             false,
		JSONMode:          false,
		Vision:            false,
		ParallelToolCalls: false,
		MaxTokens:         100,
		StreamGranularity: "token",
	})

	config := DefaultEvaluationConfig()
	config.OutputDir = b.TempDir()
	config.EnableProfiling = false
	config.ConcurrentTests = 1

	harness := NewEvaluationHarness(config)

	suite := EvaluationSuite{
		Name:    "Benchmark Suite",
		Version: "1.0",
		Tests: []EvaluationTest{
			{
				Name:   "benchmark_test",
				Prompt: "Hello",
				Model:  "test-model",
				Expected: ExpectedOutput{
					MinTokens:  1,
					MaxTokens:  50,
					MaxCostUSD: 0.01,
				},
				Tolerances: Tolerances{
					TokenCountPercent: 100.0,
					CostPercent:       100.0,
					LatencyPercent:    100.0,
					MaxLatency:        10 * time.Second,
				},
			},
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := harness.RunEvaluation(ctx, provider, suite)
		if err != nil {
			b.Fatalf("Evaluation failed: %v", err)
		}
	}
}
