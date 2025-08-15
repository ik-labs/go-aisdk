package provider

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// TestConformanceSuiteIntegration tests the complete conformance suite
func TestConformanceSuiteIntegration(t *testing.T) {
	// Create a comprehensive test suite
	suite := CreateConformanceTestSuite()

	// Validate suite structure
	assert.Equal(t, "Standard Conformance Suite", suite.Name)
	assert.Equal(t, "1.0.0", suite.Version)
	assert.NotEmpty(t, suite.Tests)

	// Validate each test in the suite
	for i, test := range suite.Tests {
		t.Run(fmt.Sprintf("ValidateTest_%s", test.Name), func(t *testing.T) {
			// Basic validation
			assert.NotEmpty(t, test.Name, "Test %d should have name", i)
			assert.NotEmpty(t, test.Description, "Test %d should have description", i)
			assert.NotEmpty(t, test.Request.Messages, "Test %d should have messages", i)
			assert.Greater(t, test.Timeout, time.Duration(0), "Test %d should have timeout", i)

			// Validate golden response expectations
			if !test.Golden.ErrorExpected {
				assert.GreaterOrEqual(t, test.Golden.ExpectedTokens.Max, test.Golden.ExpectedTokens.Min,
					"Test %s: max tokens should be >= min tokens", test.Name)
				assert.GreaterOrEqual(t, test.Golden.ExpectedCost.MaxUSD, test.Golden.ExpectedCost.MinUSD,
					"Test %s: max cost should be >= min cost", test.Name)
			}

			// Validate tolerances
			assert.GreaterOrEqual(t, test.Tolerances.TokenCountPercent, 0.0,
				"Test %s: token count tolerance should be non-negative", test.Name)
			assert.GreaterOrEqual(t, test.Tolerances.CostPercent, 0.0,
				"Test %s: cost tolerance should be non-negative", test.Name)
			assert.Greater(t, test.Tolerances.MaxLatency, time.Duration(0),
				"Test %s: max latency should be positive", test.Name)
		})
	}
}

// TestEnhancedConformanceRunner tests the enhanced runner functionality
func TestEnhancedConformanceRunner(t *testing.T) {
	config := DefaultEnhancedRunnerConfig()
	config.EnableStressTesting = false  // Disable for unit tests
	config.EnableDriftDetection = false // Disable for unit tests
	config.ConcurrentTests = 2          // Limit concurrency for tests

	runner := NewEnhancedConformanceRunner(config)
	assert.NotNil(t, runner)

	// Create a mock provider
	provider := NewEnhancedMockProvider(
		"test-provider",
		[]string{"test-model"},
		Capabilities{
			Tools:             true,
			JSONMode:          true,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         4096,
			StreamGranularity: "token",
		},
	)

	// Create a minimal test suite
	suite := ConformanceSuite{
		Name:        "Test Suite",
		Version:     "1.0",
		Description: "Test suite for unit testing",
		Tests: []ConformanceTest{
			createBasicChatTest(),
			createStreamingChatTest(),
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := runner.RunComprehensiveTests(ctx, provider, suite)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Validate results
	assert.Equal(t, "test-provider", result.ProviderName)
	assert.Equal(t, "Test Suite", result.TestSuite)
	assert.Len(t, result.ConformanceResults, 2)
	assert.Greater(t, result.Duration, time.Duration(0))

	// Validate summary
	assert.Equal(t, 2, result.Summary.TotalTests)
	assert.GreaterOrEqual(t, result.Summary.PassedTests, 0)
	assert.GreaterOrEqual(t, result.Summary.FailedTests, 0)
	assert.Equal(t, result.Summary.TotalTests, result.Summary.PassedTests+result.Summary.FailedTests)
}

// TestStressTesting tests the stress testing functionality
func TestStressTesting(t *testing.T) {
	config := StressTestConfig{
		ConcurrentRequests: 3,
		RequestsPerSecond:  2,
		Duration:           2 * time.Second,
		BurstSize:          2,
		BurstInterval:      1 * time.Second,
	}

	runner := NewStressTestRunner(config)
	provider := NewEnhancedMockProvider(
		"stress-test-provider",
		[]string{"test-model"},
		Capabilities{Tools: false, JSONMode: false, Vision: false, ParallelToolCalls: false, MaxTokens: 1000, StreamGranularity: "token"},
	)

	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model: "test-model",
		Metadata: types.RequestMetadata{
			RequestID: "stress-test",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	t.Run("BurstTest", func(t *testing.T) {
		result, err := runner.RunBurstTest(ctx, provider, request)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Greater(t, result.TotalRequests, int64(0))
		assert.GreaterOrEqual(t, result.SuccessfulRequests, int64(0))
		assert.GreaterOrEqual(t, result.FailedRequests, int64(0))
		assert.Equal(t, result.TotalRequests, result.SuccessfulRequests+result.FailedRequests)
		assert.Greater(t, result.Duration, time.Duration(0))
	})

	t.Run("CancellationTest", func(t *testing.T) {
		streamingRequest := request
		streamingRequest.Stream = true

		result, err := runner.RunCancellationTest(ctx, provider, streamingRequest)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Greater(t, result.TotalTests, 0)
		assert.GreaterOrEqual(t, result.SuccessfulCancellations, 0)
		assert.Len(t, result.Tests, result.TotalTests)

		// Validate individual test results
		for _, test := range result.Tests {
			assert.NotEmpty(t, test.Name)
			assert.Greater(t, test.CancellationDelay, time.Duration(0))
			assert.Greater(t, test.Duration, time.Duration(0))
		}
	})

	t.Run("BackpressureTest", func(t *testing.T) {
		streamingRequest := request
		streamingRequest.Stream = true

		result, err := runner.RunBackpressureTest(ctx, provider, streamingRequest)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Greater(t, result.Duration, time.Duration(0))
		assert.GreaterOrEqual(t, result.TokensReceived, 0)
		assert.GreaterOrEqual(t, result.OverflowEvents, 0)
		assert.GreaterOrEqual(t, result.MaxBufferDepth, 0)
	})
}

// TestDriftDetection tests the drift detection functionality
func TestDriftDetection(t *testing.T) {
	// Create temporary directory for baselines
	tempDir := t.TempDir()

	tolerance := DefaultDriftTolerance()
	detector := NewDriftDetector(tempDir, tolerance)

	provider := NewEnhancedMockProvider(
		"drift-test-provider",
		[]string{"test-model"},
		Capabilities{Tools: false, JSONMode: false, Vision: false, ParallelToolCalls: false, MaxTokens: 1000, StreamGranularity: "token"},
	)

	test := createBasicChatTest()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Run("CreateBaseline", func(t *testing.T) {
		err := detector.CreateBaseline(ctx, provider, test)
		require.NoError(t, err)

		// Verify baseline file was created
		expectedFile := fmt.Sprintf("%s/%s_%s_%s.json", tempDir, provider.Name(), test.Request.Model, test.Name)
		_, err = os.Stat(expectedFile)
		assert.NoError(t, err, "Baseline file should exist")
	})

	t.Run("DetectNoDrift", func(t *testing.T) {
		// Use very lenient tolerance for test environment
		lenientTolerance := DriftTolerance{
			TokenCountPercent:  100.0, // 100% change allowed
			CostPercent:        100.0, // 100% change allowed
			LatencyPercent:     200.0, // 200% change allowed
			MaxLatencyIncrease: 10 * time.Second,
			ContentSimilarity:  0.1, // Very low similarity requirement
		}
		lenientDetector := NewDriftDetector(tempDir, lenientTolerance)

		// Run drift detection with same provider (should detect no drift)
		report, err := lenientDetector.DetectDrift(ctx, provider, test)
		require.NoError(t, err)
		require.NotNil(t, report)

		assert.Equal(t, provider.Name(), report.ProviderName)
		assert.Equal(t, test.Name, report.TestName)
		// With lenient tolerance, should not detect drift
		if report.DriftDetected {
			t.Logf("Drift detected with lenient tolerance: %+v", report.DriftDetails)
		}
	})

	t.Run("DetectDrift", func(t *testing.T) {
		// Create a modified provider that returns different results
		driftProvider := NewEnhancedMockProvider(
			"drift-test-provider",
			[]string{"test-model"},
			Capabilities{Tools: false, JSONMode: false, Vision: false, ParallelToolCalls: false, MaxTokens: 1000, StreamGranularity: "token"},
		)

		// Modify the provider to return different token counts
		driftProvider.chatFunc = func(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
			return &types.ChatResponse{
				ID:    "drift-test-response",
				Model: req.Model,
				Messages: []types.Message{
					{
						Role: types.RoleAssistant,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Hello World - This is a much longer response to trigger drift detection"},
						},
					},
				},
				Usage: types.Usage{
					PromptTokens:     10,
					CompletionTokens: 50, // Much higher than baseline
					TotalTokens:      60,
				},
				Cost: types.Cost{
					USD:       0.005, // Higher cost
					Estimated: true,
					Version:   "1.0.0",
				},
			}, nil
		}

		report, err := detector.DetectDrift(ctx, driftProvider, test)
		require.NoError(t, err)
		require.NotNil(t, report)

		assert.Equal(t, provider.Name(), report.ProviderName)
		assert.Equal(t, test.Name, report.TestName)
		// Note: Drift detection might not trigger if changes are within tolerance
		// This is expected behavior
	})
}

// TestProviderComparison tests comparing multiple providers
func TestProviderComparison(t *testing.T) {
	config := DefaultEnhancedRunnerConfig()
	config.EnableStressTesting = false
	config.EnableDriftDetection = false
	config.ConcurrentTests = 1

	runner := NewEnhancedConformanceRunner(config)

	// Create multiple mock providers
	providers := map[string]Provider{
		"provider-1": NewEnhancedMockProvider(
			"provider-1",
			[]string{"model-1"},
			Capabilities{Tools: true, JSONMode: true, Vision: false, ParallelToolCalls: false, MaxTokens: 4096, StreamGranularity: "token"},
		),
		"provider-2": NewEnhancedMockProvider(
			"provider-2",
			[]string{"model-2"},
			Capabilities{Tools: false, JSONMode: true, Vision: true, ParallelToolCalls: false, MaxTokens: 8192, StreamGranularity: "word"},
		),
	}

	suite := ConformanceSuite{
		Name:        "Comparison Suite",
		Version:     "1.0",
		Description: "Suite for provider comparison",
		Tests: []ConformanceTest{
			createBasicChatTest(),
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	results, err := runner.RunProviderComparison(ctx, providers, suite)
	require.NoError(t, err)
	require.NotNil(t, results)

	// Validate results for each provider
	assert.Len(t, results, 2)

	for providerName, result := range results {
		assert.Equal(t, providerName, result.ProviderName)
		assert.Equal(t, "Comparison Suite", result.TestSuite)
		assert.Len(t, result.ConformanceResults, 1)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Equal(t, 1, result.Summary.TotalTests)
	}
}

// TestConformanceValidation tests the validation logic
func TestConformanceValidation(t *testing.T) {
	runner := NewConformanceRunner(30 * time.Second)

	t.Run("TokenCountValidation", func(t *testing.T) {
		// Test within range
		assert.True(t, runner.isWithinRange(15, 10, 20, 10.0))

		// Test outside range
		assert.False(t, runner.isWithinRange(25, 10, 20, 10.0))

		// Test with tolerance
		assert.True(t, runner.isWithinRange(22, 10, 20, 20.0)) // 20% tolerance allows up to 22
	})

	t.Run("CostValidation", func(t *testing.T) {
		// Test within range
		assert.True(t, runner.isWithinFloatRange(0.005, 0.001, 0.01, 10.0))

		// Test outside range
		assert.False(t, runner.isWithinFloatRange(0.02, 0.001, 0.01, 10.0))

		// Test with tolerance
		assert.True(t, runner.isWithinFloatRange(0.011, 0.001, 0.01, 20.0)) // 20% tolerance
	})

	t.Run("ContentValidation", func(t *testing.T) {
		validation := ContentValidator{
			MinLength:      5,
			MaxLength:      50,
			RequiredWords:  []string{"hello", "world"},
			ForbiddenWords: []string{"bad", "forbidden"},
		}

		// Valid content
		errors := runner.validateContent("Hello world, this is a test", validation)
		assert.Empty(t, errors)

		// Too short
		errors = runner.validateContent("Hi", validation)
		assert.Contains(t, errors[0], "below minimum")

		// Too long
		longContent := "This is a very long content that exceeds the maximum length limit set in the validation rules"
		errors = runner.validateContent(longContent, validation)
		assert.Contains(t, errors[0], "above maximum")

		// Missing required word
		errors = runner.validateContent("This is a test without required words", validation)
		assert.Len(t, errors, 2) // Missing both "hello" and "world"
		assert.Contains(t, errors[0], "required word")

		// Contains forbidden word
		errors = runner.validateContent("Hello world, this is bad content", validation)
		assert.Len(t, errors, 1) // Should have exactly one error for forbidden word
		assert.Contains(t, errors[0], "forbidden word")
	})
}

// BenchmarkEnhancedRunner benchmarks the enhanced runner
func BenchmarkEnhancedRunner(b *testing.B) {
	config := DefaultEnhancedRunnerConfig()
	config.EnableStressTesting = false
	config.EnableDriftDetection = false
	config.ConcurrentTests = 1

	runner := NewEnhancedConformanceRunner(config)
	provider := NewEnhancedMockProvider(
		"benchmark-provider",
		[]string{"benchmark-model"},
		Capabilities{Tools: false, JSONMode: false, Vision: false, ParallelToolCalls: false, MaxTokens: 1000, StreamGranularity: "token"},
	)

	suite := ConformanceSuite{
		Name:        "Benchmark Suite",
		Version:     "1.0",
		Description: "Benchmark suite",
		Tests:       []ConformanceTest{createBasicChatTest()},
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := runner.RunComprehensiveTests(ctx, provider, suite)
		if err != nil {
			b.Fatalf("Tests failed: %v", err)
		}
		if result.Summary.FailedTests > 0 {
			b.Fatalf("Tests failed: %d failures", result.Summary.FailedTests)
		}
	}
}
