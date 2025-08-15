package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// CIIntegration provides CI/CD integration capabilities
type CIIntegration struct {
	config CIConfig
}

// CIConfig holds CI integration configuration
type CIConfig struct {
	OutputDir          string        `json:"output_dir"`
	ReportFormat       string        `json:"report_format"` // "json", "junit", "markdown"
	FailOnDrift        bool          `json:"fail_on_drift"`
	FailOnPerformance  bool          `json:"fail_on_performance"`
	MaxDuration        time.Duration `json:"max_duration"`
	EnableSlackNotify  bool          `json:"enable_slack_notify"`
	SlackWebhookURL    string        `json:"slack_webhook_url,omitempty"`
	EnableGitHubStatus bool          `json:"enable_github_status"`
	GitHubToken        string        `json:"github_token,omitempty"`
	BaselineThreshold  float64       `json:"baseline_threshold"` // Performance degradation threshold
}

// DefaultCIConfig returns default CI configuration
func DefaultCIConfig() CIConfig {
	return CIConfig{
		OutputDir:         "./ci_reports",
		ReportFormat:      "json",
		FailOnDrift:       false, // Don't fail CI on drift by default
		FailOnPerformance: true,  // Fail CI on performance regression
		MaxDuration:       30 * time.Minute,
		BaselineThreshold: 0.2, // 20% performance degradation threshold
	}
}

// NewCIIntegration creates a new CI integration
func NewCIIntegration(config CIConfig) *CIIntegration {
	return &CIIntegration{config: config}
}

// CIReport represents a comprehensive CI test report
type CIReport struct {
	Timestamp             time.Time              `json:"timestamp"`
	Duration              time.Duration          `json:"duration"`
	Status                CIStatus               `json:"status"`
	ConformanceResults    []ConformanceResult    `json:"conformance_results"`
	EvaluationReport      *EvaluationReport      `json:"evaluation_report,omitempty"`
	BenchmarkResults      []BenchmarkResult      `json:"benchmark_results,omitempty"`
	DriftReports          []DriftReport          `json:"drift_reports,omitempty"`
	PerformanceRegression *PerformanceRegression `json:"performance_regression,omitempty"`
	Summary               CISummary              `json:"summary"`
	Recommendations       []string               `json:"recommendations"`
	Environment           map[string]string      `json:"environment"`
}

// CIStatus represents the overall CI status
type CIStatus string

const (
	CIStatusPassed  CIStatus = "passed"
	CIStatusFailed  CIStatus = "failed"
	CIStatusWarning CIStatus = "warning"
)

// CISummary provides high-level CI statistics
type CISummary struct {
	TotalTests           int     `json:"total_tests"`
	PassedTests          int     `json:"passed_tests"`
	FailedTests          int     `json:"failed_tests"`
	SkippedTests         int     `json:"skipped_tests"`
	PassRate             float64 `json:"pass_rate"`
	DriftDetected        bool    `json:"drift_detected"`
	PerformanceRegressed bool    `json:"performance_regressed"`
	CriticalIssues       int     `json:"critical_issues"`
}

// PerformanceRegression represents performance regression analysis
type PerformanceRegression struct {
	Detected          bool                          `json:"detected"`
	BaselineReport    *EvaluationReport             `json:"baseline_report,omitempty"`
	CurrentReport     *EvaluationReport             `json:"current_report,omitempty"`
	RegressionDetails []PerformanceRegressionDetail `json:"regression_details"`
	Severity          RegressionSeverity            `json:"severity"`
}

// PerformanceRegressionDetail represents a specific performance regression
type PerformanceRegressionDetail struct {
	Metric        string             `json:"metric"`
	BaselineValue string             `json:"baseline_value"`
	CurrentValue  string             `json:"current_value"`
	ChangePercent float64            `json:"change_percent"`
	Threshold     float64            `json:"threshold"`
	Severity      RegressionSeverity `json:"severity"`
}

// RegressionSeverity represents the severity of performance regression
type RegressionSeverity string

const (
	RegressionSeverityLow      RegressionSeverity = "low"
	RegressionSeverityMedium   RegressionSeverity = "medium"
	RegressionSeverityHigh     RegressionSeverity = "high"
	RegressionSeverityCritical RegressionSeverity = "critical"
)

// RunCITests runs comprehensive CI tests
func (ci *CIIntegration) RunCITests(ctx context.Context, providers map[string]Provider) (*CIReport, error) {
	report := &CIReport{
		Timestamp:   time.Now(),
		Environment: getEnvironmentInfo(),
		Summary:     CISummary{},
	}

	// Set timeout for entire CI run
	ciCtx, cancel := context.WithTimeout(ctx, ci.config.MaxDuration)
	defer cancel()

	startTime := time.Now()

	// Ensure output directory exists
	if err := os.MkdirAll(ci.config.OutputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}

	// Run conformance tests
	if err := ci.runConformanceTests(ciCtx, providers, report); err != nil {
		fmt.Printf("Warning: conformance tests failed: %v\n", err)
	}

	// Run evaluation tests
	if err := ci.runEvaluationTests(ciCtx, providers, report); err != nil {
		fmt.Printf("Warning: evaluation tests failed: %v\n", err)
	}

	// Run performance benchmarks
	if err := ci.runBenchmarkTests(ciCtx, providers, report); err != nil {
		fmt.Printf("Warning: benchmark tests failed: %v\n", err)
	}

	// Run drift detection
	if err := ci.runDriftDetection(ciCtx, providers, report); err != nil {
		fmt.Printf("Warning: drift detection failed: %v\n", err)
	}

	// Analyze performance regression
	if err := ci.analyzePerformanceRegression(report); err != nil {
		fmt.Printf("Warning: performance regression analysis failed: %v\n", err)
	}

	// Calculate final status and summary
	report.Duration = time.Since(startTime)
	ci.calculateFinalStatus(report)

	// Save report
	if err := ci.saveReport(report); err != nil {
		fmt.Printf("Warning: failed to save CI report: %v\n", err)
	}

	// Send notifications if configured
	if err := ci.sendNotifications(report); err != nil {
		fmt.Printf("Warning: failed to send notifications: %v\n", err)
	}

	return report, nil
}

// runConformanceTests runs conformance tests for all providers
func (ci *CIIntegration) runConformanceTests(ctx context.Context, providers map[string]Provider, report *CIReport) error {
	suite := CreateConformanceTestSuite()

	config := DefaultEnhancedRunnerConfig()
	config.EnableStressTesting = false  // Skip stress tests in CI for speed
	config.EnableDriftDetection = false // Handle separately

	runner := NewEnhancedConformanceRunner(config)

	for providerName, provider := range providers {
		fmt.Printf("Running conformance tests for %s...\n", providerName)

		result, err := runner.RunComprehensiveTests(ctx, provider, ConformanceSuite{
			Name:        "CI Conformance Suite",
			Version:     "1.0",
			Description: "Conformance tests for CI",
			Tests:       suite.Tests[:5], // Limit tests for CI speed
		})

		if err != nil {
			fmt.Printf("Conformance tests failed for %s: %v\n", providerName, err)
			continue
		}

		report.ConformanceResults = append(report.ConformanceResults, result.ConformanceResults...)
	}

	return nil
}

// runEvaluationTests runs evaluation tests
func (ci *CIIntegration) runEvaluationTests(ctx context.Context, providers map[string]Provider, report *CIReport) error {
	config := DefaultEvaluationConfig()
	config.OutputDir = filepath.Join(ci.config.OutputDir, "evaluation")
	config.EnableProfiling = false // Disable profiling in CI
	config.ConcurrentTests = 2     // Limit concurrency in CI

	harness := NewEvaluationHarness(config)

	// Create a simple evaluation suite for CI
	suite := EvaluationSuite{
		Name:        "CI Evaluation Suite",
		Version:     "1.0",
		Description: "Evaluation tests for CI",
		Tests: []EvaluationTest{
			{
				Name:        "ci_basic_test",
				Description: "Basic CI evaluation test",
				Prompt:      "Write a brief hello message",
				Model:       "default",
				Expected: ExpectedOutput{
					MinTokens:     5,
					MaxTokens:     50,
					MaxCostUSD:    0.01,
					RequiredWords: []string{"hello"},
				},
				Tolerances: Tolerances{
					TokenCountPercent: 50.0,
					CostPercent:       100.0,
					LatencyPercent:    200.0,
					MaxLatency:        10 * time.Second,
				},
				Budget: BudgetLimits{
					MaxCostUSD: 0.01,
					MaxLatency: 10 * time.Second,
				},
			},
		},
	}

	// Run evaluation for the first provider (to save CI time)
	for providerName, provider := range providers {
		fmt.Printf("Running evaluation tests for %s...\n", providerName)

		evalReport, err := harness.RunEvaluation(ctx, provider, suite)
		if err != nil {
			return fmt.Errorf("evaluation failed for %s: %w", providerName, err)
		}

		report.EvaluationReport = evalReport
		break // Only test first provider in CI
	}

	return nil
}

// runBenchmarkTests runs performance benchmarks
func (ci *CIIntegration) runBenchmarkTests(ctx context.Context, providers map[string]Provider, report *CIReport) error {
	config := DefaultBenchmarkConfig()
	config.BenchmarkTime = 5 * time.Second // Short benchmarks for CI
	config.WarmupRequests = 2
	config.ConcurrencyLevels = []int{1, 5} // Limited concurrency
	config.RequestSizes = []int{100}       // Single request size

	// Run benchmarks for the first provider
	for providerName, provider := range providers {
		fmt.Printf("Running benchmark tests for %s...\n", providerName)

		suite := NewBenchmarkSuite(provider, config)
		results, err := suite.RunBenchmarks(ctx)
		if err != nil {
			return fmt.Errorf("benchmarks failed for %s: %w", providerName, err)
		}

		report.BenchmarkResults = results
		break // Only test first provider in CI
	}

	return nil
}

// runDriftDetection runs drift detection
func (ci *CIIntegration) runDriftDetection(ctx context.Context, providers map[string]Provider, report *CIReport) error {
	baselineDir := filepath.Join(ci.config.OutputDir, "baselines")
	tolerance := DefaultDriftTolerance()
	detector := NewDriftDetector(baselineDir, tolerance)

	suite := CreateConformanceTestSuite()

	// Run drift detection for limited tests
	limitedTests := suite.Tests[:3] // Only first 3 tests for CI speed

	for providerName, provider := range providers {
		fmt.Printf("Running drift detection for %s...\n", providerName)

		for _, test := range limitedTests {
			driftReport, err := detector.DetectDrift(ctx, provider, test)
			if err != nil {
				// If baseline doesn't exist, create it
				if err := detector.CreateBaseline(ctx, provider, test); err != nil {
					fmt.Printf("Failed to create baseline for %s/%s: %v\n", providerName, test.Name, err)
				}
				continue
			}

			report.DriftReports = append(report.DriftReports, *driftReport)
		}
		break // Only test first provider in CI
	}

	return nil
}

// analyzePerformanceRegression analyzes performance regression
func (ci *CIIntegration) analyzePerformanceRegression(report *CIReport) error {
	if report.EvaluationReport == nil || len(report.BenchmarkResults) == 0 {
		return nil // No performance data to analyze
	}

	// Load baseline performance data if available
	baselinePath := filepath.Join(ci.config.OutputDir, "performance_baseline.json")
	baselineData, err := os.ReadFile(baselinePath)
	if err != nil {
		// No baseline exists, save current as baseline
		return ci.savePerformanceBaseline(report)
	}

	var baseline EvaluationReport
	if err := json.Unmarshal(baselineData, &baseline); err != nil {
		return fmt.Errorf("failed to unmarshal baseline: %w", err)
	}

	// Compare current performance with baseline
	regression := &PerformanceRegression{
		BaselineReport: &baseline,
		CurrentReport:  report.EvaluationReport,
	}

	// Analyze latency regression
	baselineLatency := baseline.Summary.AverageLatency
	currentLatency := report.EvaluationReport.Summary.AverageLatency

	if baselineLatency > 0 {
		latencyChange := float64(currentLatency-baselineLatency) / float64(baselineLatency)
		if latencyChange > ci.config.BaselineThreshold {
			regression.Detected = true
			regression.RegressionDetails = append(regression.RegressionDetails, PerformanceRegressionDetail{
				Metric:        "average_latency",
				BaselineValue: baselineLatency.String(),
				CurrentValue:  currentLatency.String(),
				ChangePercent: latencyChange * 100,
				Threshold:     ci.config.BaselineThreshold * 100,
				Severity:      ci.calculateRegressionSeverity(latencyChange),
			})
		}
	}

	// Analyze cost regression
	baselineCost := baseline.Summary.TotalCost
	currentCost := report.EvaluationReport.Summary.TotalCost

	if baselineCost > 0 {
		costChange := (currentCost - baselineCost) / baselineCost
		if costChange > ci.config.BaselineThreshold {
			regression.Detected = true
			regression.RegressionDetails = append(regression.RegressionDetails, PerformanceRegressionDetail{
				Metric:        "total_cost",
				BaselineValue: fmt.Sprintf("$%.6f", baselineCost),
				CurrentValue:  fmt.Sprintf("$%.6f", currentCost),
				ChangePercent: costChange * 100,
				Threshold:     ci.config.BaselineThreshold * 100,
				Severity:      ci.calculateRegressionSeverity(costChange),
			})
		}
	}

	// Determine overall severity
	if len(regression.RegressionDetails) > 0 {
		maxSeverity := RegressionSeverityLow
		for _, detail := range regression.RegressionDetails {
			if detail.Severity == RegressionSeverityCritical {
				maxSeverity = RegressionSeverityCritical
				break
			} else if detail.Severity == RegressionSeverityHigh && maxSeverity != RegressionSeverityCritical {
				maxSeverity = RegressionSeverityHigh
			} else if detail.Severity == RegressionSeverityMedium && maxSeverity == RegressionSeverityLow {
				maxSeverity = RegressionSeverityMedium
			}
		}
		regression.Severity = maxSeverity
	}

	report.PerformanceRegression = regression
	return nil
}

// calculateRegressionSeverity calculates regression severity based on change percentage
func (ci *CIIntegration) calculateRegressionSeverity(changePercent float64) RegressionSeverity {
	absChange := changePercent
	if absChange < 0 {
		absChange = -absChange
	}

	if absChange > 1.0 { // > 100% change
		return RegressionSeverityCritical
	} else if absChange > 0.5 { // > 50% change
		return RegressionSeverityHigh
	} else if absChange > 0.2 { // > 20% change
		return RegressionSeverityMedium
	}
	return RegressionSeverityLow
}

// calculateFinalStatus calculates the final CI status
func (ci *CIIntegration) calculateFinalStatus(report *CIReport) {
	// Count test results
	for _, result := range report.ConformanceResults {
		report.Summary.TotalTests++
		if result.Passed {
			report.Summary.PassedTests++
		} else {
			report.Summary.FailedTests++
		}
	}

	// Add evaluation results
	if report.EvaluationReport != nil {
		report.Summary.TotalTests += report.EvaluationReport.Summary.TotalTests
		report.Summary.PassedTests += report.EvaluationReport.Summary.PassedTests
		report.Summary.FailedTests += report.EvaluationReport.Summary.FailedTests
	}

	// Calculate pass rate
	if report.Summary.TotalTests > 0 {
		report.Summary.PassRate = float64(report.Summary.PassedTests) / float64(report.Summary.TotalTests)
	}

	// Check for drift
	for _, driftReport := range report.DriftReports {
		if driftReport.DriftDetected {
			report.Summary.DriftDetected = true
			if driftReport.Severity == DriftSeverityCritical {
				report.Summary.CriticalIssues++
			}
		}
	}

	// Check for performance regression
	if report.PerformanceRegression != nil && report.PerformanceRegression.Detected {
		report.Summary.PerformanceRegressed = true
		if report.PerformanceRegression.Severity == RegressionSeverityCritical {
			report.Summary.CriticalIssues++
		}
	}

	// Determine final status
	if report.Summary.CriticalIssues > 0 {
		report.Status = CIStatusFailed
	} else if report.Summary.FailedTests > 0 ||
		(ci.config.FailOnDrift && report.Summary.DriftDetected) ||
		(ci.config.FailOnPerformance && report.Summary.PerformanceRegressed) {
		report.Status = CIStatusFailed
	} else if report.Summary.DriftDetected || report.Summary.PerformanceRegressed {
		report.Status = CIStatusWarning
	} else {
		report.Status = CIStatusPassed
	}

	// Generate recommendations
	report.Recommendations = ci.generateRecommendations(report)
}

// generateRecommendations generates CI recommendations
func (ci *CIIntegration) generateRecommendations(report *CIReport) []string {
	var recommendations []string

	if report.Summary.FailedTests > 0 {
		recommendations = append(recommendations,
			fmt.Sprintf("%d tests failed - review test failures and fix issues", report.Summary.FailedTests))
	}

	if report.Summary.DriftDetected {
		recommendations = append(recommendations,
			"Provider drift detected - review API changes and update expectations")
	}

	if report.Summary.PerformanceRegressed {
		recommendations = append(recommendations,
			"Performance regression detected - investigate performance bottlenecks")
	}

	if report.Summary.PassRate < 0.95 {
		recommendations = append(recommendations,
			fmt.Sprintf("Pass rate %.1f%% below 95%% - improve test reliability", report.Summary.PassRate*100))
	}

	return recommendations
}

// saveReport saves the CI report
func (ci *CIIntegration) saveReport(report *CIReport) error {
	filename := fmt.Sprintf("ci_report_%s.%s",
		time.Now().Format("20060102_150405"),
		ci.config.ReportFormat)
	filepath := filepath.Join(ci.config.OutputDir, filename)

	var data []byte
	var err error

	switch ci.config.ReportFormat {
	case "json":
		data, err = json.MarshalIndent(report, "", "  ")
	case "junit":
		data, err = ci.generateJUnitReport(report)
	case "markdown":
		data, err = ci.generateMarkdownReport(report)
	default:
		data, err = json.MarshalIndent(report, "", "  ")
	}

	if err != nil {
		return fmt.Errorf("failed to marshal report: %w", err)
	}

	if err := os.WriteFile(filepath, data, 0644); err != nil {
		return fmt.Errorf("failed to write report: %w", err)
	}

	fmt.Printf("CI report saved to: %s\n", filepath)
	return nil
}

// savePerformanceBaseline saves current performance as baseline
func (ci *CIIntegration) savePerformanceBaseline(report *CIReport) error {
	if report.EvaluationReport == nil {
		return nil
	}

	baselinePath := filepath.Join(ci.config.OutputDir, "performance_baseline.json")
	data, err := json.MarshalIndent(report.EvaluationReport, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal baseline: %w", err)
	}

	if err := os.WriteFile(baselinePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write baseline: %w", err)
	}

	fmt.Printf("Performance baseline saved to: %s\n", baselinePath)
	return nil
}

// sendNotifications sends notifications if configured
func (ci *CIIntegration) sendNotifications(report *CIReport) error {
	// Placeholder for notification implementations
	// In production, would integrate with Slack, GitHub, etc.

	if ci.config.EnableSlackNotify && ci.config.SlackWebhookURL != "" {
		fmt.Printf("Would send Slack notification: Status=%s, Tests=%d/%d passed\n",
			report.Status, report.Summary.PassedTests, report.Summary.TotalTests)
	}

	if ci.config.EnableGitHubStatus && ci.config.GitHubToken != "" {
		fmt.Printf("Would update GitHub status: %s\n", report.Status)
	}

	return nil
}

// generateJUnitReport generates JUnit XML report
func (ci *CIIntegration) generateJUnitReport(report *CIReport) ([]byte, error) {
	// Simplified JUnit XML generation
	xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="AI Provider Tests" tests="%d" failures="%d" time="%.2f">
`, report.Summary.TotalTests, report.Summary.FailedTests, report.Duration.Seconds())

	for _, result := range report.ConformanceResults {
		if result.Passed {
			xml += fmt.Sprintf(`  <testcase name="%s" time="%.2f"/>
`, result.Test.Name, result.Duration.Seconds())
		} else {
			xml += fmt.Sprintf(`  <testcase name="%s" time="%.2f">
    <failure message="%s"/>
  </testcase>
`, result.Test.Name, result.Duration.Seconds(), result.Error)
		}
	}

	xml += "</testsuite>"
	return []byte(xml), nil
}

// generateMarkdownReport generates Markdown report
func (ci *CIIntegration) generateMarkdownReport(report *CIReport) ([]byte, error) {
	md := fmt.Sprintf(`# CI Test Report

**Status:** %s  
**Timestamp:** %s  
**Duration:** %v  

## Summary

- **Total Tests:** %d
- **Passed:** %d
- **Failed:** %d
- **Pass Rate:** %.1f%%
- **Drift Detected:** %v
- **Performance Regressed:** %v

`, report.Status, report.Timestamp.Format(time.RFC3339), report.Duration,
		report.Summary.TotalTests, report.Summary.PassedTests, report.Summary.FailedTests,
		report.Summary.PassRate*100, report.Summary.DriftDetected, report.Summary.PerformanceRegressed)

	if len(report.Recommendations) > 0 {
		md += "## Recommendations\n\n"
		for _, rec := range report.Recommendations {
			md += fmt.Sprintf("- %s\n", rec)
		}
		md += "\n"
	}

	return []byte(md), nil
}
