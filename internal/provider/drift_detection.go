package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DriftDetector detects changes in provider behavior over time
type DriftDetector struct {
	baselineDir string
	tolerance   DriftTolerance
}

// DriftTolerance defines acceptable drift thresholds
type DriftTolerance struct {
	TokenCountPercent  float64       `json:"token_count_percent"`
	CostPercent        float64       `json:"cost_percent"`
	LatencyPercent     float64       `json:"latency_percent"`
	MaxLatencyIncrease time.Duration `json:"max_latency_increase"`
	ContentSimilarity  float64       `json:"content_similarity"` // 0.0 to 1.0
}

// DefaultDriftTolerance returns default drift tolerance settings
func DefaultDriftTolerance() DriftTolerance {
	return DriftTolerance{
		TokenCountPercent:  25.0, // 25% change in token count
		CostPercent:        30.0, // 30% change in cost
		LatencyPercent:     50.0, // 50% change in latency
		MaxLatencyIncrease: 2 * time.Second,
		ContentSimilarity:  0.7, // 70% content similarity required
	}
}

// NewDriftDetector creates a new drift detector
func NewDriftDetector(baselineDir string, tolerance DriftTolerance) *DriftDetector {
	return &DriftDetector{
		baselineDir: baselineDir,
		tolerance:   tolerance,
	}
}

// BaselineResult represents a baseline test result
type BaselineResult struct {
	TestName     string                 `json:"test_name"`
	ProviderName string                 `json:"provider_name"`
	Model        string                 `json:"model"`
	Timestamp    time.Time              `json:"timestamp"`
	Result       ConformanceResult      `json:"result"`
	Environment  map[string]string      `json:"environment"`
	SDKVersion   string                 `json:"sdk_version"`
	Metadata     map[string]interface{} `json:"metadata"`
}

// DriftReport represents a drift detection report
type DriftReport struct {
	ProviderName    string            `json:"provider_name"`
	Model           string            `json:"model"`
	TestName        string            `json:"test_name"`
	BaselineResult  BaselineResult    `json:"baseline_result"`
	CurrentResult   ConformanceResult `json:"current_result"`
	DriftDetected   bool              `json:"drift_detected"`
	DriftDetails    []DriftDetail     `json:"drift_details"`
	Severity        DriftSeverity     `json:"severity"`
	Timestamp       time.Time         `json:"timestamp"`
	Recommendations []string          `json:"recommendations"`
}

// DriftDetail represents a specific drift finding
type DriftDetail struct {
	Metric        string        `json:"metric"`
	BaselineValue string        `json:"baseline_value"`
	CurrentValue  string        `json:"current_value"`
	ChangePercent float64       `json:"change_percent"`
	Threshold     float64       `json:"threshold"`
	Severity      DriftSeverity `json:"severity"`
	Description   string        `json:"description"`
}

// DriftSeverity represents the severity of detected drift
type DriftSeverity string

const (
	DriftSeverityLow      DriftSeverity = "low"
	DriftSeverityMedium   DriftSeverity = "medium"
	DriftSeverityHigh     DriftSeverity = "high"
	DriftSeverityCritical DriftSeverity = "critical"
)

// CreateBaseline creates a baseline for a provider and test
func (d *DriftDetector) CreateBaseline(ctx context.Context, provider Provider, test ConformanceTest) error {
	runner := NewConformanceRunner(60 * time.Second)
	result := runner.RunTest(ctx, provider, test)

	baseline := BaselineResult{
		TestName:     test.Name,
		ProviderName: provider.Name(),
		Model:        test.Request.Model,
		Timestamp:    time.Now(),
		Result:       result,
		Environment:  getEnvironmentInfo(),
		SDKVersion:   "1.0.0", // Would be injected at build time
		Metadata: map[string]interface{}{
			"test_description": test.Description,
			"test_tags":        test.Tags,
		},
	}

	return d.saveBaseline(baseline)
}

// DetectDrift detects drift by comparing current results with baseline
func (d *DriftDetector) DetectDrift(ctx context.Context, provider Provider, test ConformanceTest) (*DriftReport, error) {
	// Load baseline
	baseline, err := d.loadBaseline(provider.Name(), test.Request.Model, test.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to load baseline: %w", err)
	}

	// Run current test
	runner := NewConformanceRunner(60 * time.Second)
	currentResult := runner.RunTest(ctx, provider, test)

	// Compare results
	report := &DriftReport{
		ProviderName:   provider.Name(),
		Model:          test.Request.Model,
		TestName:       test.Name,
		BaselineResult: *baseline,
		CurrentResult:  currentResult,
		Timestamp:      time.Now(),
		DriftDetails:   make([]DriftDetail, 0),
	}

	// Check for drift in various metrics
	d.checkTokenCountDrift(report)
	d.checkCostDrift(report)
	d.checkLatencyDrift(report)
	d.checkContentDrift(report)
	d.checkErrorDrift(report)

	// Determine overall severity and drift status
	report.DriftDetected = len(report.DriftDetails) > 0
	report.Severity = d.calculateOverallSeverity(report.DriftDetails)
	report.Recommendations = d.generateRecommendations(report)

	return report, nil
}

// checkTokenCountDrift checks for drift in token counts
func (d *DriftDetector) checkTokenCountDrift(report *DriftReport) {
	baseline := report.BaselineResult.Result.Details.ActualTokens
	current := report.CurrentResult.Details.ActualTokens

	if baseline == 0 {
		return // Can't calculate percentage change
	}

	changePercent := float64(current-baseline) / float64(baseline) * 100
	absChangePercent := changePercent
	if absChangePercent < 0 {
		absChangePercent = -absChangePercent
	}

	if absChangePercent > d.tolerance.TokenCountPercent {
		severity := DriftSeverityLow
		if absChangePercent > d.tolerance.TokenCountPercent*2 {
			severity = DriftSeverityMedium
		}
		if absChangePercent > d.tolerance.TokenCountPercent*4 {
			severity = DriftSeverityHigh
		}

		detail := DriftDetail{
			Metric:        "token_count",
			BaselineValue: fmt.Sprintf("%d", baseline),
			CurrentValue:  fmt.Sprintf("%d", current),
			ChangePercent: changePercent,
			Threshold:     d.tolerance.TokenCountPercent,
			Severity:      severity,
			Description:   fmt.Sprintf("Token count changed by %.1f%% (threshold: %.1f%%)", changePercent, d.tolerance.TokenCountPercent),
		}
		report.DriftDetails = append(report.DriftDetails, detail)
	}
}

// checkCostDrift checks for drift in costs
func (d *DriftDetector) checkCostDrift(report *DriftReport) {
	baseline := report.BaselineResult.Result.Details.ActualCost
	current := report.CurrentResult.Details.ActualCost

	if baseline == 0 {
		return
	}

	changePercent := (current - baseline) / baseline * 100
	absChangePercent := changePercent
	if absChangePercent < 0 {
		absChangePercent = -absChangePercent
	}

	if absChangePercent > d.tolerance.CostPercent {
		severity := DriftSeverityLow
		if absChangePercent > d.tolerance.CostPercent*2 {
			severity = DriftSeverityMedium
		}
		if absChangePercent > d.tolerance.CostPercent*3 {
			severity = DriftSeverityHigh
		}

		detail := DriftDetail{
			Metric:        "cost",
			BaselineValue: fmt.Sprintf("$%.6f", baseline),
			CurrentValue:  fmt.Sprintf("$%.6f", current),
			ChangePercent: changePercent,
			Threshold:     d.tolerance.CostPercent,
			Severity:      severity,
			Description:   fmt.Sprintf("Cost changed by %.1f%% (threshold: %.1f%%)", changePercent, d.tolerance.CostPercent),
		}
		report.DriftDetails = append(report.DriftDetails, detail)
	}
}

// checkLatencyDrift checks for drift in latency
func (d *DriftDetector) checkLatencyDrift(report *DriftReport) {
	baseline := report.BaselineResult.Result.Details.ActualLatency
	current := report.CurrentResult.Details.ActualLatency

	if baseline == 0 {
		return
	}

	changePercent := float64(current-baseline) / float64(baseline) * 100
	absChangePercent := changePercent
	if absChangePercent < 0 {
		absChangePercent = -absChangePercent
	}

	latencyIncrease := current - baseline

	if absChangePercent > d.tolerance.LatencyPercent || latencyIncrease > d.tolerance.MaxLatencyIncrease {
		severity := DriftSeverityLow
		if absChangePercent > d.tolerance.LatencyPercent*2 || latencyIncrease > d.tolerance.MaxLatencyIncrease*2 {
			severity = DriftSeverityMedium
		}
		if absChangePercent > d.tolerance.LatencyPercent*3 || latencyIncrease > d.tolerance.MaxLatencyIncrease*3 {
			severity = DriftSeverityHigh
		}

		detail := DriftDetail{
			Metric:        "latency",
			BaselineValue: baseline.String(),
			CurrentValue:  current.String(),
			ChangePercent: changePercent,
			Threshold:     d.tolerance.LatencyPercent,
			Severity:      severity,
			Description:   fmt.Sprintf("Latency changed by %.1f%% (threshold: %.1f%%), increase: %v", changePercent, d.tolerance.LatencyPercent, latencyIncrease),
		}
		report.DriftDetails = append(report.DriftDetails, detail)
	}
}

// checkContentDrift checks for drift in content quality/similarity
func (d *DriftDetector) checkContentDrift(report *DriftReport) {
	baselineLength := report.BaselineResult.Result.Details.ContentLength
	currentLength := report.CurrentResult.Details.ContentLength

	// Simple content drift detection based on length change
	if baselineLength == 0 {
		return
	}

	lengthChangePercent := float64(currentLength-baselineLength) / float64(baselineLength) * 100
	absLengthChange := lengthChangePercent
	if absLengthChange < 0 {
		absLengthChange = -absLengthChange
	}

	// Use a higher threshold for content length changes
	contentLengthThreshold := 50.0 // 50% change in content length

	if absLengthChange > contentLengthThreshold {
		severity := DriftSeverityLow
		if absLengthChange > contentLengthThreshold*2 {
			severity = DriftSeverityMedium
		}

		detail := DriftDetail{
			Metric:        "content_length",
			BaselineValue: fmt.Sprintf("%d chars", baselineLength),
			CurrentValue:  fmt.Sprintf("%d chars", currentLength),
			ChangePercent: lengthChangePercent,
			Threshold:     contentLengthThreshold,
			Severity:      severity,
			Description:   fmt.Sprintf("Content length changed by %.1f%% (threshold: %.1f%%)", lengthChangePercent, contentLengthThreshold),
		}
		report.DriftDetails = append(report.DriftDetails, detail)
	}
}

// checkErrorDrift checks for changes in error patterns
func (d *DriftDetector) checkErrorDrift(report *DriftReport) {
	baselineHadError := report.BaselineResult.Result.Error != nil
	currentHasError := report.CurrentResult.Error != nil

	// Check if error status changed
	if baselineHadError != currentHasError {
		severity := DriftSeverityHigh
		if !baselineHadError && currentHasError {
			severity = DriftSeverityCritical // New errors are critical
		}

		detail := DriftDetail{
			Metric:        "error_status",
			BaselineValue: fmt.Sprintf("error: %v", baselineHadError),
			CurrentValue:  fmt.Sprintf("error: %v", currentHasError),
			ChangePercent: 100.0, // Complete change
			Threshold:     0.0,   // Any change is significant
			Severity:      severity,
			Description:   fmt.Sprintf("Error status changed from %v to %v", baselineHadError, currentHasError),
		}
		report.DriftDetails = append(report.DriftDetails, detail)
	}

	// Check if error types changed (if both have errors)
	if baselineHadError && currentHasError {
		baselineError := report.BaselineResult.Result.Error.Error()
		currentError := report.CurrentResult.Error.Error()

		if baselineError != currentError {
			detail := DriftDetail{
				Metric:        "error_type",
				BaselineValue: baselineError,
				CurrentValue:  currentError,
				ChangePercent: 100.0,
				Threshold:     0.0,
				Severity:      DriftSeverityMedium,
				Description:   "Error message/type changed",
			}
			report.DriftDetails = append(report.DriftDetails, detail)
		}
	}
}

// calculateOverallSeverity determines the overall severity from individual drift details
func (d *DriftDetector) calculateOverallSeverity(details []DriftDetail) DriftSeverity {
	if len(details) == 0 {
		return DriftSeverityLow
	}

	maxSeverity := DriftSeverityLow
	for _, detail := range details {
		if detail.Severity == DriftSeverityCritical {
			return DriftSeverityCritical
		}
		if detail.Severity == DriftSeverityHigh && maxSeverity != DriftSeverityCritical {
			maxSeverity = DriftSeverityHigh
		}
		if detail.Severity == DriftSeverityMedium && maxSeverity == DriftSeverityLow {
			maxSeverity = DriftSeverityMedium
		}
	}

	return maxSeverity
}

// generateRecommendations generates recommendations based on drift findings
func (d *DriftDetector) generateRecommendations(report *DriftReport) []string {
	recommendations := make([]string, 0)

	for _, detail := range report.DriftDetails {
		switch detail.Metric {
		case "token_count":
			if detail.ChangePercent > 0 {
				recommendations = append(recommendations, "Token count increased - check if model is generating more verbose responses")
			} else {
				recommendations = append(recommendations, "Token count decreased - verify model is providing complete responses")
			}

		case "cost":
			if detail.ChangePercent > 0 {
				recommendations = append(recommendations, "Cost increased - review pricing changes or token usage patterns")
			} else {
				recommendations = append(recommendations, "Cost decreased - verify pricing accuracy and model behavior")
			}

		case "latency":
			if detail.ChangePercent > 0 {
				recommendations = append(recommendations, "Latency increased - check provider performance and network conditions")
			} else {
				recommendations = append(recommendations, "Latency improved - document performance improvements")
			}

		case "content_length":
			recommendations = append(recommendations, "Content length changed significantly - review response quality and completeness")

		case "error_status":
			if report.CurrentResult.Error != nil {
				recommendations = append(recommendations, "New errors detected - investigate provider API changes or configuration issues")
			} else {
				recommendations = append(recommendations, "Errors resolved - document fixes and monitor stability")
			}

		case "error_type":
			recommendations = append(recommendations, "Error types changed - update error handling and monitoring")
		}
	}

	// Add general recommendations based on severity
	switch report.Severity {
	case DriftSeverityCritical:
		recommendations = append(recommendations, "CRITICAL: Immediate investigation required - consider rolling back or implementing workarounds")
	case DriftSeverityHigh:
		recommendations = append(recommendations, "HIGH: Schedule investigation within 24 hours - monitor closely")
	case DriftSeverityMedium:
		recommendations = append(recommendations, "MEDIUM: Review changes within a week - update baselines if changes are expected")
	case DriftSeverityLow:
		recommendations = append(recommendations, "LOW: Monitor trends - consider updating tolerance thresholds if changes are acceptable")
	}

	return recommendations
}

// saveBaseline saves a baseline result to disk
func (d *DriftDetector) saveBaseline(baseline BaselineResult) error {
	filename := fmt.Sprintf("%s_%s_%s.json", baseline.ProviderName, baseline.Model, baseline.TestName)
	filepath := filepath.Join(d.baselineDir, filename)

	// Ensure directory exists
	if err := os.MkdirAll(d.baselineDir, 0755); err != nil {
		return fmt.Errorf("failed to create baseline directory: %w", err)
	}

	data, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal baseline: %w", err)
	}

	if err := os.WriteFile(filepath, data, 0644); err != nil {
		return fmt.Errorf("failed to write baseline file: %w", err)
	}

	return nil
}

// loadBaseline loads a baseline result from disk
func (d *DriftDetector) loadBaseline(providerName, model, testName string) (*BaselineResult, error) {
	filename := fmt.Sprintf("%s_%s_%s.json", providerName, model, testName)
	filepath := filepath.Join(d.baselineDir, filename)

	data, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read baseline file: %w", err)
	}

	var baseline BaselineResult
	if err := json.Unmarshal(data, &baseline); err != nil {
		return nil, fmt.Errorf("failed to unmarshal baseline: %w", err)
	}

	return &baseline, nil
}

// getEnvironmentInfo collects environment information for baseline context
func getEnvironmentInfo() map[string]string {
	env := make(map[string]string)

	// Collect relevant environment variables (without sensitive data)
	envVars := []string{
		"GO_VERSION",
		"GOOS",
		"GOARCH",
		"CI",
		"GITHUB_ACTIONS",
		"BUILDKITE",
	}

	for _, key := range envVars {
		if value := os.Getenv(key); value != "" {
			env[key] = value
		}
	}

	// Add timestamp for reference
	env["baseline_created"] = time.Now().Format(time.RFC3339)

	return env
}

// RunNightlyDriftDetection runs drift detection for all providers and tests
func (d *DriftDetector) RunNightlyDriftDetection(ctx context.Context, providers map[string]Provider, tests []ConformanceTest) ([]DriftReport, error) {
	var reports []DriftReport

	for providerName, provider := range providers {
		for _, test := range tests {
			// Skip tests that don't apply to this provider
			if !d.testAppliesTo(provider, test) {
				continue
			}

			report, err := d.DetectDrift(ctx, provider, test)
			if err != nil {
				// Log error but continue with other tests
				fmt.Printf("Error detecting drift for %s/%s: %v\n", providerName, test.Name, err)
				continue
			}

			reports = append(reports, *report)
		}
	}

	return reports, nil
}

// testAppliesTo checks if a test applies to a specific provider
func (d *DriftDetector) testAppliesTo(provider Provider, test ConformanceTest) bool {
	capabilities := provider.Capabilities()

	// Check if provider supports required capabilities
	if len(test.Request.Tools) > 0 && !capabilities.Tools {
		return false
	}

	if test.Request.JSONMode && !capabilities.JSONMode {
		return false
	}

	// Check if model is supported
	if test.Request.Model != "default" {
		// Would check if provider supports the specific model
		// For now, assume all providers support their default models
	}

	return true
}
