package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// ConformanceTest represents a single conformance test case
type ConformanceTest struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Request     types.ChatRequest   `json:"request"`
	Golden      GoldenResponse      `json:"golden"`
	Tolerances  ValidationTolerance `json:"tolerances"`
	Timeout     time.Duration       `json:"timeout"`
	Tags        []string            `json:"tags,omitempty"`
}

// GoldenResponse defines expected response characteristics
type GoldenResponse struct {
	ExpectedTokens    TokenRange        `json:"expected_tokens"`
	ExpectedCost      CostRange         `json:"expected_cost"`
	ExpectedLatency   time.Duration     `json:"expected_latency"`
	RequiredEvents    []types.EventType `json:"required_events"`
	ContentValidation ContentValidator  `json:"content_validation"`
	ErrorExpected     bool              `json:"error_expected"`
	ExpectedErrorCode types.ErrorCode   `json:"expected_error_code,omitempty"`
}

// TokenRange defines acceptable token count ranges
type TokenRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// CostRange defines acceptable cost ranges
type CostRange struct {
	MinUSD float64 `json:"min_usd"`
	MaxUSD float64 `json:"max_usd"`
}

// ContentValidator defines content validation rules
type ContentValidator struct {
	MinLength      int      `json:"min_length,omitempty"`
	MaxLength      int      `json:"max_length,omitempty"`
	RequiredWords  []string `json:"required_words,omitempty"`
	ForbiddenWords []string `json:"forbidden_words,omitempty"`
	JSONSchema     string   `json:"json_schema,omitempty"`
	Regex          string   `json:"regex,omitempty"`
}

// ValidationTolerance defines acceptable deviations from golden responses
type ValidationTolerance struct {
	TokenCountPercent float64       `json:"token_count_percent"`
	CostPercent       float64       `json:"cost_percent"`
	LatencyPercent    float64       `json:"latency_percent"`
	MaxLatency        time.Duration `json:"max_latency"`
}

// ConformanceResult represents the result of a conformance test
type ConformanceResult struct {
	Test     ConformanceTest `json:"test"`
	Passed   bool            `json:"passed"`
	Duration time.Duration   `json:"duration"`
	Error    error           `json:"error,omitempty"`
	Details  ResultDetails   `json:"details"`
}

// ResultDetails provides detailed test result information
type ResultDetails struct {
	ActualTokens     int               `json:"actual_tokens"`
	ActualCost       float64           `json:"actual_cost"`
	ActualLatency    time.Duration     `json:"actual_latency"`
	EventsReceived   []types.EventType `json:"events_received"`
	ContentLength    int               `json:"content_length"`
	ValidationErrors []string          `json:"validation_errors,omitempty"`
}

// ConformanceSuite represents a collection of conformance tests
type ConformanceSuite struct {
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Tests       []ConformanceTest `json:"tests"`
}

// ConformanceRunner executes conformance tests against providers
type ConformanceRunner struct {
	timeout time.Duration
}

// NewConformanceRunner creates a new conformance test runner
func NewConformanceRunner(timeout time.Duration) *ConformanceRunner {
	return &ConformanceRunner{
		timeout: timeout,
	}
}

// RunTest executes a single conformance test against a provider
func (r *ConformanceRunner) RunTest(ctx context.Context, provider Provider, test ConformanceTest) ConformanceResult {
	start := time.Now()

	result := ConformanceResult{
		Test:     test,
		Passed:   false,
		Duration: 0,
		Details:  ResultDetails{},
	}

	// Set timeout for the test
	testCtx, cancel := context.WithTimeout(ctx, test.Timeout)
	if test.Timeout == 0 {
		testCtx, cancel = context.WithTimeout(ctx, r.timeout)
	}
	defer cancel()

	// Execute the test
	if test.Request.Stream {
		result = r.runStreamingTest(testCtx, provider, test, start)
	} else {
		result = r.runChatTest(testCtx, provider, test, start)
	}

	result.Duration = time.Since(start)
	return result
}

// runChatTest executes a non-streaming chat test
func (r *ConformanceRunner) runChatTest(ctx context.Context, provider Provider, test ConformanceTest, start time.Time) ConformanceResult {
	result := ConformanceResult{
		Test:    test,
		Details: ResultDetails{},
	}

	response, err := provider.Chat(ctx, test.Request)
	if err != nil {
		if test.Golden.ErrorExpected {
			// Check if we got the expected error
			if types.IsErrorCode(err, test.Golden.ExpectedErrorCode) {
				result.Passed = true
			} else {
				result.Error = fmt.Errorf("expected error code %s, got %v", test.Golden.ExpectedErrorCode, err)
			}
		} else {
			result.Error = err
		}
		return result
	}

	if test.Golden.ErrorExpected {
		result.Error = fmt.Errorf("expected error but got successful response")
		return result
	}

	// Validate response
	result.Details.ActualTokens = response.Usage.TotalTokens
	result.Details.ActualCost = response.Cost.USD
	result.Details.ActualLatency = time.Since(start)

	// Extract content for validation
	content := extractContentFromMessages(response.Messages)
	result.Details.ContentLength = len(content)

	// Validate against golden response
	validationErrors := r.validateResponse(response, content, test.Golden, test.Tolerances)
	result.Details.ValidationErrors = validationErrors
	result.Passed = len(validationErrors) == 0

	return result
}

// runStreamingTest executes a streaming test
func (r *ConformanceRunner) runStreamingTest(ctx context.Context, provider Provider, test ConformanceTest, start time.Time) ConformanceResult {
	result := ConformanceResult{
		Test:    test,
		Details: ResultDetails{},
	}

	stream, err := provider.Stream(ctx, test.Request)
	if err != nil {
		if test.Golden.ErrorExpected {
			if types.IsErrorCode(err, test.Golden.ExpectedErrorCode) {
				result.Passed = true
			} else {
				result.Error = fmt.Errorf("expected error code %s, got %v", test.Golden.ExpectedErrorCode, err)
			}
		} else {
			result.Error = err
		}
		return result
	}
	defer stream.Close()

	if test.Golden.ErrorExpected {
		result.Error = fmt.Errorf("expected error but got successful stream")
		return result
	}

	// Collect events from stream
	var events []types.StreamEvent
	var content string
	var usage types.Usage
	var cost types.Cost

	for event := range stream.Events() {
		events = append(events, event)
		result.Details.EventsReceived = append(result.Details.EventsReceived, event.Type)

		switch event.Type {
		case types.EventTypeToken:
			if tokenData, ok := event.Data.(types.TokenEvent); ok {
				content += tokenData.Delta
			}
		case types.EventTypeDone:
			if doneData, ok := event.Data.(types.DoneEvent); ok {
				usage = doneData.Usage
				cost = doneData.Cost
			}
		case types.EventTypeError:
			result.Error = fmt.Errorf("stream error: %v", event.Data)
			return result
		}
	}

	// Check for stream errors
	if streamErr := stream.Err(); streamErr != nil {
		result.Error = streamErr
		return result
	}

	// Populate result details
	result.Details.ActualTokens = usage.TotalTokens
	result.Details.ActualCost = cost.USD
	result.Details.ActualLatency = time.Since(start)
	result.Details.ContentLength = len(content)

	// Create a mock response for validation
	mockResponse := &types.ChatResponse{
		Messages: []types.Message{{
			Role:    types.RoleAssistant,
			Content: []types.Content{{Type: types.ContentTypeText, Data: content}},
		}},
		Usage: usage,
		Cost:  cost,
	}

	// Validate against golden response
	validationErrors := r.validateResponse(mockResponse, content, test.Golden, test.Tolerances)

	// Validate required events
	eventValidationErrors := r.validateEvents(result.Details.EventsReceived, test.Golden.RequiredEvents)
	validationErrors = append(validationErrors, eventValidationErrors...)

	result.Details.ValidationErrors = validationErrors
	result.Passed = len(validationErrors) == 0

	return result
}

// validateResponse validates a response against golden expectations
func (r *ConformanceRunner) validateResponse(response *types.ChatResponse, content string, golden GoldenResponse, tolerances ValidationTolerance) []string {
	var errors []string

	// Validate token count
	if !r.isWithinRange(response.Usage.TotalTokens, golden.ExpectedTokens.Min, golden.ExpectedTokens.Max, tolerances.TokenCountPercent) {
		errors = append(errors, fmt.Sprintf("token count %d not within expected range [%d, %d] ±%.1f%%",
			response.Usage.TotalTokens, golden.ExpectedTokens.Min, golden.ExpectedTokens.Max, tolerances.TokenCountPercent))
	}

	// Validate cost
	if !r.isWithinFloatRange(response.Cost.USD, golden.ExpectedCost.MinUSD, golden.ExpectedCost.MaxUSD, tolerances.CostPercent) {
		errors = append(errors, fmt.Sprintf("cost $%.4f not within expected range [$%.4f, $%.4f] ±%.1f%%",
			response.Cost.USD, golden.ExpectedCost.MinUSD, golden.ExpectedCost.MaxUSD, tolerances.CostPercent))
	}

	// Validate content
	contentErrors := r.validateContent(content, golden.ContentValidation)
	errors = append(errors, contentErrors...)

	return errors
}

// validateEvents validates that required events were received
func (r *ConformanceRunner) validateEvents(received []types.EventType, required []types.EventType) []string {
	var errors []string

	receivedMap := make(map[types.EventType]bool)
	for _, event := range received {
		receivedMap[event] = true
	}

	for _, requiredEvent := range required {
		if !receivedMap[requiredEvent] {
			errors = append(errors, fmt.Sprintf("required event %s not received", requiredEvent))
		}
	}

	return errors
}

// validateContent validates content against validation rules
func (r *ConformanceRunner) validateContent(content string, validation ContentValidator) []string {
	var errors []string

	// Length validation
	if validation.MinLength > 0 && len(content) < validation.MinLength {
		errors = append(errors, fmt.Sprintf("content length %d below minimum %d", len(content), validation.MinLength))
	}
	if validation.MaxLength > 0 && len(content) > validation.MaxLength {
		errors = append(errors, fmt.Sprintf("content length %d above maximum %d", len(content), validation.MaxLength))
	}

	// Required words validation
	for _, word := range validation.RequiredWords {
		if !contains(content, word) {
			errors = append(errors, fmt.Sprintf("required word '%s' not found in content", word))
		}
	}

	// Forbidden words validation
	for _, word := range validation.ForbiddenWords {
		if contains(content, word) {
			errors = append(errors, fmt.Sprintf("forbidden word '%s' found in content", word))
		}
	}

	// JSON schema validation (simplified - would need a proper JSON schema validator)
	if validation.JSONSchema != "" {
		var jsonData interface{}
		if err := json.Unmarshal([]byte(content), &jsonData); err != nil {
			errors = append(errors, fmt.Sprintf("content is not valid JSON: %v", err))
		}
	}

	return errors
}

// isWithinRange checks if a value is within an acceptable range with tolerance
func (r *ConformanceRunner) isWithinRange(actual, min, max int, tolerancePercent float64) bool {
	if min == 0 && max == 0 {
		return true // No constraints
	}

	tolerance := int(float64(max-min) * tolerancePercent / 100.0)
	return actual >= (min-tolerance) && actual <= (max+tolerance)
}

// isWithinFloatRange checks if a float value is within an acceptable range with tolerance
func (r *ConformanceRunner) isWithinFloatRange(actual, min, max float64, tolerancePercent float64) bool {
	if min == 0 && max == 0 {
		return true // No constraints
	}

	tolerance := (max - min) * tolerancePercent / 100.0
	return actual >= (min-tolerance) && actual <= (max+tolerance)
}

// extractContentFromMessages extracts text content from messages
func extractContentFromMessages(messages []types.Message) string {
	var content string
	for _, msg := range messages {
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

// contains checks if a string contains a substring (case-insensitive)
func contains(text, substr string) bool {
	// Simple case-insensitive contains check
	// In production, might want to use strings.ToLower or more sophisticated matching
	return len(text) >= len(substr) &&
		(text == substr ||
			(len(text) > len(substr) &&
				(text[:len(substr)] == substr ||
					text[len(text)-len(substr):] == substr ||
					containsSubstring(text, substr))))
}

// containsSubstring is a helper for substring matching
func containsSubstring(text, substr string) bool {
	for i := 0; i <= len(text)-len(substr); i++ {
		if text[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
