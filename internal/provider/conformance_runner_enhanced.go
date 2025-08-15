package provider

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// EnhancedConformanceRunner provides comprehensive conformance testing capabilities
type EnhancedConformanceRunner struct {
	baseRunner    *ConformanceRunner
	stressRunner  *StressTestRunner
	driftDetector *DriftDetector
	config        EnhancedRunnerConfig
}

// EnhancedRunnerConfig holds configuration for the enhanced runner
type EnhancedRunnerConfig struct {
	Timeout              time.Duration
	ConcurrentTests      int
	StressTestConfig     StressTestConfig
	DriftTolerance       DriftTolerance
	BaselineDir          string
	EnableStressTesting  bool
	EnableDriftDetection bool
	FailOnDrift          bool
	MaxRetries           int
}

// DefaultEnhancedRunnerConfig returns default configuration
func DefaultEnhancedRunnerConfig() EnhancedRunnerConfig {
	return EnhancedRunnerConfig{
		Timeout:         60 * time.Second,
		ConcurrentTests: 4,
		StressTestConfig: StressTestConfig{
			ConcurrentRequests: 10,
			RequestsPerSecond:  5,
			Duration:           30 * time.Second,
			BurstSize:          5,
			BurstInterval:      5 * time.Second,
		},
		DriftTolerance:       DefaultDriftTolerance(),
		BaselineDir:          "./baselines",
		EnableStressTesting:  true,
		EnableDriftDetection: true,
		FailOnDrift:          false,
		MaxRetries:           3,
	}
}

// NewEnhancedConformanceRunner creates a new enhanced conformance runner
func NewEnhancedConformanceRunner(config EnhancedRunnerConfig) *EnhancedConformanceRunner {
	return &EnhancedConformanceRunner{
		baseRunner:    NewConformanceRunner(config.Timeout),
		stressRunner:  NewStressTestRunner(config.StressTestConfig),
		driftDetector: NewDriftDetector(config.BaselineDir, config.DriftTolerance),
		config:        config,
	}
}

// ComprehensiveTestResult holds results from all types of testing
type ComprehensiveTestResult struct {
	ProviderName        string                       `json:"provider_name"`
	TestSuite           string                       `json:"test_suite"`
	StartTime           time.Time                    `json:"start_time"`
	EndTime             time.Time                    `json:"end_time"`
	Duration            time.Duration                `json:"duration"`
	ConformanceResults  []ConformanceResult          `json:"conformance_results"`
	StressTestResults   map[string]*StressTestResult `json:"stress_test_results,omitempty"`
	CancellationResults *CancellationTestResult      `json:"cancellation_results,omitempty"`
	BackpressureResults *BackpressureTestResult      `json:"backpressure_results,omitempty"`
	DriftReports        []DriftReport                `json:"drift_reports,omitempty"`
	Summary             TestSummary                  `json:"summary"`
}

// TestSummary provides a high-level summary of test results
type TestSummary struct {
	TotalTests      int           `json:"total_tests"`
	PassedTests     int           `json:"passed_tests"`
	FailedTests     int           `json:"failed_tests"`
	SkippedTests    int           `json:"skipped_tests"`
	AverageLatency  time.Duration `json:"average_latency"`
	TotalCost       float64       `json:"total_cost"`
	DriftDetected   bool          `json:"drift_detected"`
	CriticalIssues  int           `json:"critical_issues"`
	Recommendations []string      `json:"recommendations"`
}

// RunComprehensiveTests runs all types of tests against a provider
func (r *EnhancedConformanceRunner) RunComprehensiveTests(ctx context.Context, provider Provider, suite ConformanceSuite) (*ComprehensiveTestResult, error) {
	result := &ComprehensiveTestResult{
		ProviderName:       provider.Name(),
		TestSuite:          suite.Name,
		StartTime:          time.Now(),
		ConformanceResults: make([]ConformanceResult, 0),
		StressTestResults:  make(map[string]*StressTestResult),
		DriftReports:       make([]DriftReport, 0),
	}

	// Run conformance tests
	conformanceResults, err := r.runConformanceTests(ctx, provider, suite.Tests)
	if err != nil {
		return nil, fmt.Errorf("conformance tests failed: %w", err)
	}
	result.ConformanceResults = conformanceResults

	// Run stress tests if enabled
	if r.config.EnableStressTesting {
		stressResults, err := r.runStressTests(ctx, provider, suite.Tests)
		if err != nil {
			fmt.Printf("Warning: stress tests failed: %v\n", err)
		} else {
			result.StressTestResults = stressResults
		}

		// Run cancellation tests
		cancellationResult, err := r.runCancellationTests(ctx, provider, suite.Tests)
		if err != nil {
			fmt.Printf("Warning: cancellation tests failed: %v\n", err)
		} else {
			result.CancellationResults = cancellationResult
		}

		// Run backpressure tests
		backpressureResult, err := r.runBackpressureTests(ctx, provider, suite.Tests)
		if err != nil {
			fmt.Printf("Warning: backpressure tests failed: %v\n", err)
		} else {
			result.BackpressureResults = backpressureResult
		}
	}

	// Run drift detection if enabled
	if r.config.EnableDriftDetection {
		driftReports, err := r.runDriftDetection(ctx, provider, suite.Tests)
		if err != nil {
			fmt.Printf("Warning: drift detection failed: %v\n", err)
		} else {
			result.DriftReports = driftReports
		}
	}

	// Calculate summary
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)
	result.Summary = r.calculateSummary(result)

	return result, nil
}

// runConformanceTests runs the standard conformance test suite
func (r *EnhancedConformanceRunner) runConformanceTests(ctx context.Context, provider Provider, tests []ConformanceTest) ([]ConformanceResult, error) {
	results := make([]ConformanceResult, len(tests))

	// Use semaphore to limit concurrent tests
	semaphore := make(chan struct{}, r.config.ConcurrentTests)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for i, test := range tests {
		wg.Add(1)
		go func(index int, t ConformanceTest) {
			defer wg.Done()

			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			// Run test with retries
			var result ConformanceResult
			for attempt := 0; attempt <= r.config.MaxRetries; attempt++ {
				result = r.baseRunner.RunTest(ctx, provider, t)

				// If test passed or error is not retryable, break
				if result.Passed || (result.Error != nil && !types.IsRetryableError(result.Error)) {
					break
				}

				// Wait before retry
				if attempt < r.config.MaxRetries {
					time.Sleep(time.Duration(attempt+1) * time.Second)
				}
			}

			mu.Lock()
			results[index] = result
			mu.Unlock()
		}(i, test)
	}

	wg.Wait()
	return results, nil
}

// runStressTests runs stress tests on a subset of conformance tests
func (r *EnhancedConformanceRunner) runStressTests(ctx context.Context, provider Provider, tests []ConformanceTest) (map[string]*StressTestResult, error) {
	results := make(map[string]*StressTestResult)

	// Select tests suitable for stress testing
	stressTests := r.selectStressTests(tests)

	for _, test := range stressTests {
		result, err := r.stressRunner.RunBurstTest(ctx, provider, test.Request)
		if err != nil {
			fmt.Printf("Stress test %s failed: %v\n", test.Name, err)
			continue
		}
		results[test.Name] = result
	}

	return results, nil
}

// runCancellationTests runs cancellation tests
func (r *EnhancedConformanceRunner) runCancellationTests(ctx context.Context, provider Provider, tests []ConformanceTest) (*CancellationTestResult, error) {
	// Find a suitable streaming test
	streamingTest := r.findStreamingTest(tests)
	if streamingTest == nil {
		return nil, fmt.Errorf("no suitable streaming test found for cancellation testing")
	}

	return r.stressRunner.RunCancellationTest(ctx, provider, streamingTest.Request)
}

// runBackpressureTests runs backpressure tests
func (r *EnhancedConformanceRunner) runBackpressureTests(ctx context.Context, provider Provider, tests []ConformanceTest) (*BackpressureTestResult, error) {
	// Find a suitable streaming test
	streamingTest := r.findStreamingTest(tests)
	if streamingTest == nil {
		return nil, fmt.Errorf("no suitable streaming test found for backpressure testing")
	}

	return r.stressRunner.RunBackpressureTest(ctx, provider, streamingTest.Request)
}

// runDriftDetection runs drift detection against baselines
func (r *EnhancedConformanceRunner) runDriftDetection(ctx context.Context, provider Provider, tests []ConformanceTest) ([]DriftReport, error) {
	var reports []DriftReport

	for _, test := range tests {
		// Skip tests that don't apply to this provider
		if !r.testAppliesTo(provider, test) {
			continue
		}

		report, err := r.driftDetector.DetectDrift(ctx, provider, test)
		if err != nil {
			// If baseline doesn't exist, create it
			if err.Error() == "failed to load baseline: failed to read baseline file: open ./baselines/"+provider.Name()+"_"+test.Request.Model+"_"+test.Name+".json: no such file or directory" {
				fmt.Printf("Creating baseline for %s/%s\n", provider.Name(), test.Name)
				if createErr := r.driftDetector.CreateBaseline(ctx, provider, test); createErr != nil {
					fmt.Printf("Failed to create baseline: %v\n", createErr)
				}
				continue
			}
			fmt.Printf("Drift detection failed for %s: %v\n", test.Name, err)
			continue
		}

		reports = append(reports, *report)
	}

	return reports, nil
}

// selectStressTests selects tests suitable for stress testing
func (r *EnhancedConformanceRunner) selectStressTests(tests []ConformanceTest) []ConformanceTest {
	var selected []ConformanceTest

	for _, test := range tests {
		// Select basic tests that are suitable for stress testing
		if containsString(test.Tags, "basic") || containsString(test.Tags, "streaming") {
			// Avoid tests that are expected to fail or have special requirements
			if !test.Golden.ErrorExpected && !containsString(test.Tags, "error_handling") {
				selected = append(selected, test)
			}
		}
	}

	// Limit to a reasonable number for stress testing
	if len(selected) > 3 {
		selected = selected[:3]
	}

	return selected
}

// findStreamingTest finds a suitable streaming test
func (r *EnhancedConformanceRunner) findStreamingTest(tests []ConformanceTest) *ConformanceTest {
	for _, test := range tests {
		if test.Request.Stream && !test.Golden.ErrorExpected {
			return &test
		}
	}
	return nil
}

// testAppliesTo checks if a test applies to a provider
func (r *EnhancedConformanceRunner) testAppliesTo(provider Provider, test ConformanceTest) bool {
	capabilities := provider.Capabilities()

	// Check tool support
	if len(test.Request.Tools) > 0 && !capabilities.Tools {
		return false
	}

	// Check JSON mode support
	if test.Request.JSONMode && !capabilities.JSONMode {
		return false
	}

	// Check vision support (if test has image content)
	for _, msg := range test.Request.Messages {
		for _, content := range msg.Content {
			if content.Type == types.ContentTypeImage && !capabilities.Vision {
				return false
			}
		}
	}

	return true
}

// calculateSummary calculates a summary of all test results
func (r *EnhancedConformanceRunner) calculateSummary(result *ComprehensiveTestResult) TestSummary {
	summary := TestSummary{
		TotalTests:      len(result.ConformanceResults),
		Recommendations: make([]string, 0),
	}

	var totalLatency time.Duration
	var totalCost float64

	// Analyze conformance results
	for _, conformanceResult := range result.ConformanceResults {
		if conformanceResult.Passed {
			summary.PassedTests++
		} else {
			summary.FailedTests++
		}

		totalLatency += conformanceResult.Details.ActualLatency
		totalCost += conformanceResult.Details.ActualCost
	}

	// Calculate averages
	if summary.TotalTests > 0 {
		summary.AverageLatency = totalLatency / time.Duration(summary.TotalTests)
	}
	summary.TotalCost = totalCost

	// Analyze drift reports
	for _, driftReport := range result.DriftReports {
		if driftReport.DriftDetected {
			summary.DriftDetected = true
			if driftReport.Severity == DriftSeverityCritical {
				summary.CriticalIssues++
			}
		}
		summary.Recommendations = append(summary.Recommendations, driftReport.Recommendations...)
	}

	// Analyze stress test results
	for testName, stressResult := range result.StressTestResults {
		if stressResult.FailedRequests > stressResult.SuccessfulRequests {
			summary.Recommendations = append(summary.Recommendations,
				fmt.Sprintf("Stress test %s shows high failure rate: %d/%d failed",
					testName, stressResult.FailedRequests, stressResult.TotalRequests))
		}

		if stressResult.P95Latency > 5*time.Second {
			summary.Recommendations = append(summary.Recommendations,
				fmt.Sprintf("Stress test %s shows high P95 latency: %v", testName, stressResult.P95Latency))
		}
	}

	// Analyze cancellation results
	if result.CancellationResults != nil {
		successRate := float64(result.CancellationResults.SuccessfulCancellations) / float64(result.CancellationResults.TotalTests)
		if successRate < 0.8 {
			summary.Recommendations = append(summary.Recommendations,
				fmt.Sprintf("Low cancellation success rate: %.1f%% - review stream cancellation handling", successRate*100))
		}
	}

	// Analyze backpressure results
	if result.BackpressureResults != nil {
		if !result.BackpressureResults.HandledBackpressure {
			summary.Recommendations = append(summary.Recommendations,
				"Backpressure handling not detected - review stream buffer management")
		}
	}

	// Add general recommendations based on results
	if summary.FailedTests > 0 {
		summary.Recommendations = append(summary.Recommendations,
			fmt.Sprintf("%d conformance tests failed - review provider implementation", summary.FailedTests))
	}

	if summary.AverageLatency > 2*time.Second {
		summary.Recommendations = append(summary.Recommendations,
			fmt.Sprintf("High average latency: %v - investigate performance issues", summary.AverageLatency))
	}

	return summary
}

// containsString checks if a slice contains a string
func containsString(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// RunProviderComparison runs tests against multiple providers for comparison
func (r *EnhancedConformanceRunner) RunProviderComparison(ctx context.Context, providers map[string]Provider, suite ConformanceSuite) (map[string]*ComprehensiveTestResult, error) {
	results := make(map[string]*ComprehensiveTestResult)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for name, provider := range providers {
		wg.Add(1)
		go func(providerName string, p Provider) {
			defer wg.Done()

			result, err := r.RunComprehensiveTests(ctx, p, suite)
			if err != nil {
				fmt.Printf("Tests failed for provider %s: %v\n", providerName, err)
				return
			}

			mu.Lock()
			results[providerName] = result
			mu.Unlock()
		}(name, provider)
	}

	wg.Wait()
	return results, nil
}
