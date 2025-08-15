package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// EvaluationHarness provides comprehensive evaluation capabilities
type EvaluationHarness struct {
	config EvaluationConfig
}

// EvaluationConfig holds configuration for the evaluation harness
type EvaluationConfig struct {
	OutputDir          string             `json:"output_dir"`
	ConcurrentTests    int                `json:"concurrent_tests"`
	Timeout            time.Duration      `json:"timeout"`
	MemoryProfilePath  string             `json:"memory_profile_path,omitempty"`
	CPUProfilePath     string             `json:"cpu_profile_path,omitempty"`
	EnableProfiling    bool               `json:"enable_profiling"`
	PerformanceTargets PerformanceTargets `json:"performance_targets"`
	GoldenOutputsDir   string             `json:"golden_outputs_dir"`
	EnableGoldenTests  bool               `json:"enable_golden_tests"`
}

// PerformanceTargets defines performance expectations
type PerformanceTargets struct {
	FirstTokenLatency time.Duration `json:"first_token_latency"` // Target: ≤ 300ms
	P95Latency        time.Duration `json:"p95_latency"`         // Target: ≤ 1.5s
	Throughput        float64       `json:"throughput"`          // Requests per second
	MaxMemoryMB       int           `json:"max_memory_mb"`       // Maximum memory usage
	MaxGoroutines     int           `json:"max_goroutines"`      // Maximum goroutines
}

// DefaultPerformanceTargets returns default performance targets
func DefaultPerformanceTargets() PerformanceTargets {
	return PerformanceTargets{
		FirstTokenLatency: 300 * time.Millisecond,
		P95Latency:        1500 * time.Millisecond,
		Throughput:        10.0, // 10 requests per second
		MaxMemoryMB:       100,  // 100MB max memory
		MaxGoroutines:     50,   // 50 goroutines max
	}
}

// DefaultEvaluationConfig returns default evaluation configuration
func DefaultEvaluationConfig() EvaluationConfig {
	return EvaluationConfig{
		OutputDir:          "./evaluation_results",
		ConcurrentTests:    4,
		Timeout:            60 * time.Second,
		EnableProfiling:    true,
		PerformanceTargets: DefaultPerformanceTargets(),
		GoldenOutputsDir:   "./golden_outputs",
		EnableGoldenTests:  true,
	}
}

// NewEvaluationHarness creates a new evaluation harness
func NewEvaluationHarness(config EvaluationConfig) *EvaluationHarness {
	return &EvaluationHarness{config: config}
}

// EvaluationSuite represents a collection of evaluation tests
type EvaluationSuite struct {
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	Description string           `json:"description"`
	Tests       []EvaluationTest `json:"tests"`
}

// EvaluationTest represents a single evaluation test
type EvaluationTest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Prompt      string         `json:"prompt"`
	Model       string         `json:"model"`
	Expected    ExpectedOutput `json:"expected"`
	Tolerances  Tolerances     `json:"tolerances"`
	Budget      BudgetLimits   `json:"budget"`
	Tags        []string       `json:"tags,omitempty"`
}

// ExpectedOutput defines expected test outputs
type ExpectedOutput struct {
	MinTokens       int                    `json:"min_tokens"`
	MaxTokens       int                    `json:"max_tokens"`
	MaxCostUSD      float64                `json:"max_cost_usd"`
	ContentPatterns []string               `json:"content_patterns,omitempty"`
	JSONSchema      map[string]interface{} `json:"json_schema,omitempty"`
	RequiredWords   []string               `json:"required_words,omitempty"`
	ForbiddenWords  []string               `json:"forbidden_words,omitempty"`
	GoldenFile      string                 `json:"golden_file,omitempty"`
}

// Tolerances defines acceptable deviations
type Tolerances struct {
	TokenCountPercent float64       `json:"token_count_percent"`
	CostPercent       float64       `json:"cost_percent"`
	LatencyPercent    float64       `json:"latency_percent"`
	MaxLatency        time.Duration `json:"max_latency"`
	ContentSimilarity float64       `json:"content_similarity"` // 0.0 to 1.0
}

// BudgetLimits defines resource limits for tests
type BudgetLimits struct {
	MaxCostUSD  float64       `json:"max_cost_usd"`
	MaxLatency  time.Duration `json:"max_latency"`
	MaxRetries  int           `json:"max_retries"`
	MaxMemoryMB int           `json:"max_memory_mb"`
}

// EvaluationResult represents the result of an evaluation test
type EvaluationResult struct {
	Test             EvaluationTest      `json:"test"`
	Passed           bool                `json:"passed"`
	Duration         time.Duration       `json:"duration"`
	Error            error               `json:"error,omitempty"`
	Response         *types.ChatResponse `json:"response,omitempty"`
	Performance      PerformanceMetrics  `json:"performance"`
	ValidationErrors []string            `json:"validation_errors,omitempty"`
	GoldenComparison *GoldenComparison   `json:"golden_comparison,omitempty"`
}

// PerformanceMetrics holds performance measurement data
type PerformanceMetrics struct {
	FirstTokenLatency time.Duration `json:"first_token_latency"`
	TotalLatency      time.Duration `json:"total_latency"`
	TokensPerSecond   float64       `json:"tokens_per_second"`
	CostUSD           float64       `json:"cost_usd"`
	MemoryUsageMB     float64       `json:"memory_usage_mb"`
	GoroutineCount    int           `json:"goroutine_count"`
	CPUUsagePercent   float64       `json:"cpu_usage_percent"`
}

// GoldenComparison represents comparison with golden outputs
type GoldenComparison struct {
	SimilarityScore float64  `json:"similarity_score"`
	Differences     []string `json:"differences,omitempty"`
	Passed          bool     `json:"passed"`
}

// EvaluationReport represents the complete evaluation report
type EvaluationReport struct {
	Suite             EvaluationSuite    `json:"suite"`
	Provider          string             `json:"provider"`
	StartTime         time.Time          `json:"start_time"`
	EndTime           time.Time          `json:"end_time"`
	Duration          time.Duration      `json:"duration"`
	Results           []EvaluationResult `json:"results"`
	Summary           EvaluationSummary  `json:"summary"`
	PerformanceReport PerformanceReport  `json:"performance_report"`
}

// EvaluationSummary provides high-level evaluation statistics
type EvaluationSummary struct {
	TotalTests       int           `json:"total_tests"`
	PassedTests      int           `json:"passed_tests"`
	FailedTests      int           `json:"failed_tests"`
	AverageLatency   time.Duration `json:"average_latency"`
	TotalCost        float64       `json:"total_cost"`
	PassRate         float64       `json:"pass_rate"`
	PerformanceScore float64       `json:"performance_score"` // 0.0 to 1.0
}

// PerformanceReport provides detailed performance analysis
type PerformanceReport struct {
	LatencyP50      time.Duration   `json:"latency_p50"`
	LatencyP95      time.Duration   `json:"latency_p95"`
	LatencyP99      time.Duration   `json:"latency_p99"`
	ThroughputRPS   float64         `json:"throughput_rps"`
	PeakMemoryMB    float64         `json:"peak_memory_mb"`
	PeakGoroutines  int             `json:"peak_goroutines"`
	TargetsMet      map[string]bool `json:"targets_met"`
	Recommendations []string        `json:"recommendations"`
}

// RunEvaluation runs the complete evaluation suite against a provider
func (h *EvaluationHarness) RunEvaluation(ctx context.Context, provider Provider, suite EvaluationSuite) (*EvaluationReport, error) {
	report := &EvaluationReport{
		Suite:     suite,
		Provider:  provider.Name(),
		StartTime: time.Now(),
		Results:   make([]EvaluationResult, len(suite.Tests)),
	}

	// Ensure output directory exists
	if err := os.MkdirAll(h.config.OutputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}

	// Start profiling if enabled
	if h.config.EnableProfiling {
		if err := h.startProfiling(); err != nil {
			fmt.Printf("Warning: failed to start profiling: %v\n", err)
		}
		defer h.stopProfiling()
	}

	// Run tests concurrently
	semaphore := make(chan struct{}, h.config.ConcurrentTests)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for i, test := range suite.Tests {
		wg.Add(1)
		go func(index int, t EvaluationTest) {
			defer wg.Done()

			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			result := h.runSingleTest(ctx, provider, t)

			mu.Lock()
			report.Results[index] = result
			mu.Unlock()
		}(i, test)
	}

	wg.Wait()

	// Calculate summary and performance report
	report.EndTime = time.Now()
	report.Duration = report.EndTime.Sub(report.StartTime)
	report.Summary = h.calculateSummary(report.Results)
	report.PerformanceReport = h.calculatePerformanceReport(report.Results)

	// Save report
	if err := h.saveReport(report); err != nil {
		fmt.Printf("Warning: failed to save report: %v\n", err)
	}

	return report, nil
}

// runSingleTest runs a single evaluation test
func (h *EvaluationHarness) runSingleTest(ctx context.Context, provider Provider, test EvaluationTest) EvaluationResult {
	result := EvaluationResult{
		Test: test,
	}

	// Create test context with timeout
	testCtx, cancel := context.WithTimeout(ctx, h.config.Timeout)
	defer cancel()

	// Measure performance
	startTime := time.Now()
	var memBefore runtime.MemStats
	runtime.ReadMemStats(&memBefore)
	goroutinesBefore := runtime.NumGoroutine()

	// Create request
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: test.Prompt},
				},
			},
		},
		Model:     test.Model,
		MaxTokens: test.Expected.MaxTokens,
		Metadata: types.RequestMetadata{
			RequestID: fmt.Sprintf("eval-%s-%d", test.Name, time.Now().UnixNano()),
		},
	}

	// Execute request
	response, err := provider.Chat(testCtx, request)

	// Measure performance after
	endTime := time.Now()
	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)
	goroutinesAfter := runtime.NumGoroutine()

	result.Duration = endTime.Sub(startTime)
	result.Performance = PerformanceMetrics{
		TotalLatency:   result.Duration,
		MemoryUsageMB:  float64(memAfter.Alloc-memBefore.Alloc) / 1024 / 1024,
		GoroutineCount: goroutinesAfter - goroutinesBefore,
	}

	if err != nil {
		result.Error = err
		return result
	}

	result.Response = response

	// Calculate additional performance metrics
	if response.Usage.TotalTokens > 0 {
		result.Performance.TokensPerSecond = float64(response.Usage.TotalTokens) / result.Duration.Seconds()
	}
	result.Performance.CostUSD = response.Cost.USD

	// Validate results
	validationErrors := h.validateResult(response, test.Expected, test.Tolerances)
	result.ValidationErrors = validationErrors

	// Compare with golden outputs if enabled
	if h.config.EnableGoldenTests && test.Expected.GoldenFile != "" {
		comparison, err := h.compareWithGolden(response, test.Expected.GoldenFile)
		if err != nil {
			result.ValidationErrors = append(result.ValidationErrors, fmt.Sprintf("Golden comparison failed: %v", err))
		} else {
			result.GoldenComparison = comparison
		}
	}

	// Determine if test passed
	result.Passed = len(result.ValidationErrors) == 0 &&
		(result.GoldenComparison == nil || result.GoldenComparison.Passed)

	return result
}

// validateResult validates a response against expected outputs
func (h *EvaluationHarness) validateResult(response *types.ChatResponse, expected ExpectedOutput, tolerances Tolerances) []string {
	var errors []string

	// Validate token count
	if response.Usage.TotalTokens < expected.MinTokens {
		errors = append(errors, fmt.Sprintf("Token count %d below minimum %d", response.Usage.TotalTokens, expected.MinTokens))
	}
	if expected.MaxTokens > 0 && response.Usage.TotalTokens > expected.MaxTokens {
		errors = append(errors, fmt.Sprintf("Token count %d above maximum %d", response.Usage.TotalTokens, expected.MaxTokens))
	}

	// Validate cost
	if expected.MaxCostUSD > 0 && response.Cost.USD > expected.MaxCostUSD {
		errors = append(errors, fmt.Sprintf("Cost $%.6f exceeds maximum $%.6f", response.Cost.USD, expected.MaxCostUSD))
	}

	// Extract content for validation
	content := extractContentFromResponse(response)

	// Validate required words
	for _, word := range expected.RequiredWords {
		if !contains(content, word) {
			errors = append(errors, fmt.Sprintf("Required word '%s' not found in content", word))
		}
	}

	// Validate forbidden words
	for _, word := range expected.ForbiddenWords {
		if contains(content, word) {
			errors = append(errors, fmt.Sprintf("Forbidden word '%s' found in content", word))
		}
	}

	// Validate JSON schema if specified
	if expected.JSONSchema != nil {
		if err := h.validateJSONSchema(content, expected.JSONSchema); err != nil {
			errors = append(errors, fmt.Sprintf("JSON schema validation failed: %v", err))
		}
	}

	// Validate content patterns
	for _, pattern := range expected.ContentPatterns {
		if matched, err := h.matchPattern(content, pattern); err != nil {
			errors = append(errors, fmt.Sprintf("Pattern matching error: %v", err))
		} else if !matched {
			errors = append(errors, fmt.Sprintf("Content does not match pattern: %s", pattern))
		}
	}

	return errors
}

// compareWithGolden compares response with golden output
func (h *EvaluationHarness) compareWithGolden(response *types.ChatResponse, goldenFile string) (*GoldenComparison, error) {
	goldenPath := filepath.Join(h.config.GoldenOutputsDir, goldenFile)

	goldenData, err := os.ReadFile(goldenPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read golden file: %w", err)
	}

	var goldenResponse types.ChatResponse
	if err := json.Unmarshal(goldenData, &goldenResponse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal golden response: %w", err)
	}

	// Calculate similarity
	actualContent := extractContentFromResponse(response)
	goldenContent := extractContentFromResponse(&goldenResponse)

	similarity := h.calculateContentSimilarity(actualContent, goldenContent)

	comparison := &GoldenComparison{
		SimilarityScore: similarity,
		Passed:          similarity >= 0.8, // 80% similarity threshold
	}

	// Find differences
	if similarity < 1.0 {
		comparison.Differences = h.findContentDifferences(actualContent, goldenContent)
	}

	return comparison, nil
}

// calculateSummary calculates evaluation summary statistics
func (h *EvaluationHarness) calculateSummary(results []EvaluationResult) EvaluationSummary {
	summary := EvaluationSummary{
		TotalTests: len(results),
	}

	var totalLatency time.Duration
	var totalCost float64

	for _, result := range results {
		if result.Passed {
			summary.PassedTests++
		} else {
			summary.FailedTests++
		}

		totalLatency += result.Duration
		if result.Response != nil {
			totalCost += result.Response.Cost.USD
		}
	}

	if summary.TotalTests > 0 {
		summary.AverageLatency = totalLatency / time.Duration(summary.TotalTests)
		summary.PassRate = float64(summary.PassedTests) / float64(summary.TotalTests)
	}

	summary.TotalCost = totalCost

	// Calculate performance score based on targets
	summary.PerformanceScore = h.calculatePerformanceScore(results)

	return summary
}

// calculatePerformanceReport calculates detailed performance metrics
func (h *EvaluationHarness) calculatePerformanceReport(results []EvaluationResult) PerformanceReport {
	if len(results) == 0 {
		return PerformanceReport{}
	}

	// Collect latencies
	latencies := make([]time.Duration, 0, len(results))
	var totalRequests float64
	var totalDuration time.Duration
	var peakMemory float64
	var peakGoroutines int

	for _, result := range results {
		latencies = append(latencies, result.Duration)
		totalRequests++
		totalDuration += result.Duration

		if result.Performance.MemoryUsageMB > peakMemory {
			peakMemory = result.Performance.MemoryUsageMB
		}
		if result.Performance.GoroutineCount > peakGoroutines {
			peakGoroutines = result.Performance.GoroutineCount
		}
	}

	// Sort latencies for percentile calculation
	sortDurations(latencies)

	report := PerformanceReport{
		LatencyP50:     calculatePercentileDuration(latencies, 50),
		LatencyP95:     calculatePercentileDuration(latencies, 95),
		LatencyP99:     calculatePercentileDuration(latencies, 99),
		PeakMemoryMB:   peakMemory,
		PeakGoroutines: peakGoroutines,
		TargetsMet:     make(map[string]bool),
	}

	// Calculate throughput (simplified)
	if totalDuration > 0 {
		report.ThroughputRPS = totalRequests / totalDuration.Seconds()
	}

	// Check targets
	targets := h.config.PerformanceTargets
	report.TargetsMet["first_token_latency"] = report.LatencyP50 <= targets.FirstTokenLatency
	report.TargetsMet["p95_latency"] = report.LatencyP95 <= targets.P95Latency
	report.TargetsMet["throughput"] = report.ThroughputRPS >= targets.Throughput
	report.TargetsMet["memory"] = report.PeakMemoryMB <= float64(targets.MaxMemoryMB)
	report.TargetsMet["goroutines"] = report.PeakGoroutines <= targets.MaxGoroutines

	// Generate recommendations
	report.Recommendations = h.generatePerformanceRecommendations(report, targets)

	return report
}

// Helper functions

func extractContentFromResponse(response *types.ChatResponse) string {
	var content string
	for _, msg := range response.Messages {
		for _, c := range msg.Content {
			if c.Type == types.ContentTypeText {
				if text, ok := c.Data.(string); ok {
					content += text
				}
			}
		}
	}
	return content
}

func (h *EvaluationHarness) validateJSONSchema(content string, schema map[string]interface{}) error {
	// Simple JSON validation - in production would use a proper JSON schema validator
	var data interface{}
	if err := json.Unmarshal([]byte(content), &data); err != nil {
		return fmt.Errorf("content is not valid JSON: %w", err)
	}
	return nil
}

func (h *EvaluationHarness) matchPattern(content, pattern string) (bool, error) {
	// Simple pattern matching - in production would use regex or more sophisticated matching
	return contains(content, pattern), nil
}

func (h *EvaluationHarness) calculateContentSimilarity(content1, content2 string) float64 {
	// Simple similarity calculation - in production would use more sophisticated algorithms
	if content1 == content2 {
		return 1.0
	}

	// Calculate based on common words
	words1 := splitWords(content1)
	words2 := splitWords(content2)

	if len(words1) == 0 && len(words2) == 0 {
		return 1.0
	}
	if len(words1) == 0 || len(words2) == 0 {
		return 0.0
	}

	common := 0
	for _, word1 := range words1 {
		for _, word2 := range words2 {
			if word1 == word2 {
				common++
				break
			}
		}
	}

	return float64(common) / float64(max(len(words1), len(words2)))
}

func (h *EvaluationHarness) findContentDifferences(content1, content2 string) []string {
	// Simple difference detection
	differences := make([]string, 0)

	if len(content1) != len(content2) {
		differences = append(differences, fmt.Sprintf("Length differs: %d vs %d", len(content1), len(content2)))
	}

	words1 := splitWords(content1)
	words2 := splitWords(content2)

	if len(words1) != len(words2) {
		differences = append(differences, fmt.Sprintf("Word count differs: %d vs %d", len(words1), len(words2)))
	}

	return differences
}

func (h *EvaluationHarness) calculatePerformanceScore(results []EvaluationResult) float64 {
	if len(results) == 0 {
		return 0.0
	}

	// Simple performance scoring based on targets
	score := 0.0
	targets := h.config.PerformanceTargets

	for _, result := range results {
		if result.Duration <= targets.FirstTokenLatency {
			score += 0.3
		}
		if result.Performance.MemoryUsageMB <= float64(targets.MaxMemoryMB) {
			score += 0.2
		}
		if result.Performance.GoroutineCount <= targets.MaxGoroutines {
			score += 0.2
		}
		if result.Response != nil && result.Response.Cost.USD <= 0.01 { // Reasonable cost threshold
			score += 0.3
		}
	}

	return score / float64(len(results))
}

func (h *EvaluationHarness) generatePerformanceRecommendations(report PerformanceReport, targets PerformanceTargets) []string {
	recommendations := make([]string, 0)

	if !report.TargetsMet["first_token_latency"] {
		recommendations = append(recommendations, fmt.Sprintf("First token latency %v exceeds target %v - optimize request processing", report.LatencyP50, targets.FirstTokenLatency))
	}

	if !report.TargetsMet["p95_latency"] {
		recommendations = append(recommendations, fmt.Sprintf("P95 latency %v exceeds target %v - investigate performance bottlenecks", report.LatencyP95, targets.P95Latency))
	}

	if !report.TargetsMet["throughput"] {
		recommendations = append(recommendations, fmt.Sprintf("Throughput %.2f RPS below target %.2f - consider connection pooling or concurrency optimization", report.ThroughputRPS, targets.Throughput))
	}

	if !report.TargetsMet["memory"] {
		recommendations = append(recommendations, fmt.Sprintf("Peak memory %.2f MB exceeds target %d MB - investigate memory leaks or optimize buffer usage", report.PeakMemoryMB, targets.MaxMemoryMB))
	}

	if !report.TargetsMet["goroutines"] {
		recommendations = append(recommendations, fmt.Sprintf("Peak goroutines %d exceeds target %d - review goroutine lifecycle management", report.PeakGoroutines, targets.MaxGoroutines))
	}

	return recommendations
}

func (h *EvaluationHarness) saveReport(report *EvaluationReport) error {
	filename := fmt.Sprintf("evaluation_report_%s_%s.json", report.Provider, time.Now().Format("20060102_150405"))
	filepath := filepath.Join(h.config.OutputDir, filename)

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal report: %w", err)
	}

	if err := os.WriteFile(filepath, data, 0644); err != nil {
		return fmt.Errorf("failed to write report file: %w", err)
	}

	fmt.Printf("Evaluation report saved to: %s\n", filepath)
	return nil
}

func (h *EvaluationHarness) startProfiling() error {
	// Profiling would be implemented here using pprof
	// For now, just create placeholder files
	if h.config.CPUProfilePath != "" {
		if err := os.MkdirAll(filepath.Dir(h.config.CPUProfilePath), 0755); err != nil {
			return err
		}
	}
	if h.config.MemoryProfilePath != "" {
		if err := os.MkdirAll(filepath.Dir(h.config.MemoryProfilePath), 0755); err != nil {
			return err
		}
	}
	return nil
}

func (h *EvaluationHarness) stopProfiling() {
	// Stop profiling - would be implemented with pprof
}

// Utility functions

func splitWords(text string) []string {
	// Simple word splitting - in production would use more sophisticated tokenization
	words := make([]string, 0)
	current := ""

	for _, char := range text {
		if char == ' ' || char == '\n' || char == '\t' {
			if current != "" {
				words = append(words, current)
				current = ""
			}
		} else {
			current += string(char)
		}
	}

	if current != "" {
		words = append(words, current)
	}

	return words
}

func sortDurations(durations []time.Duration) {
	// Simple bubble sort for durations
	for i := 0; i < len(durations); i++ {
		for j := 0; j < len(durations)-1-i; j++ {
			if durations[j] > durations[j+1] {
				durations[j], durations[j+1] = durations[j+1], durations[j]
			}
		}
	}
}

func calculatePercentileDuration(sorted []time.Duration, percentile int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}

	index := (percentile * len(sorted)) / 100
	if index >= len(sorted) {
		index = len(sorted) - 1
	}

	return sorted[index]
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
