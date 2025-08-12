package structured

import (
	"context"
	"fmt"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// RetryConfig configures validation retry behavior
type RetryConfig struct {
	MaxAttempts   int           `json:"max_attempts"`
	BaseDelay     time.Duration `json:"base_delay"`
	MaxDelay      time.Duration `json:"max_delay"`
	JitterPercent float64       `json:"jitter_percent"`
	SystemHints   bool          `json:"system_hints"` // Whether to add system hints for retry
}

// DefaultRetryConfig returns a sensible default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts:   3,
		BaseDelay:     100 * time.Millisecond,
		MaxDelay:      2 * time.Second,
		JitterPercent: 0.1,
		SystemHints:   true,
	}
}

// ValidationRetryHandler handles validation failures with retry logic
type ValidationRetryHandler struct {
	config RetryConfig
}

// NewValidationRetryHandler creates a new retry handler
func NewValidationRetryHandler(config RetryConfig) *ValidationRetryHandler {
	return &ValidationRetryHandler{
		config: config,
	}
}

// RetryResult represents the result of a retry attempt
type RetryResult struct {
	Success        bool              `json:"success"`
	Attempts       int               `json:"attempts"`
	LastError      *ValidationResult `json:"last_error,omitempty"`
	SystemHints    []string          `json:"system_hints,omitempty"`
	ShouldFallback bool              `json:"should_fallback"`
}

// ShouldRetry determines if a validation failure should be retried
func (h *ValidationRetryHandler) ShouldRetry(validationResult *ValidationResult, attempt int) bool {
	if attempt >= h.config.MaxAttempts {
		return false
	}

	if validationResult == nil || validationResult.Valid {
		return false
	}

	// Check if errors are retryable
	for _, err := range validationResult.Errors {
		if h.isRetryableError(err) {
			return true
		}
	}

	return false
}

// GenerateSystemHints creates system hints to help with validation retry
func (h *ValidationRetryHandler) GenerateSystemHints(validationResult *ValidationResult) []string {
	if !h.config.SystemHints || validationResult == nil {
		return nil
	}

	var hints []string

	for _, err := range validationResult.Errors {
		switch err.Code {
		case "required_field_missing":
			hints = append(hints, fmt.Sprintf("Please ensure the required field '%s' is included in your response", extractFieldName(err.Path)))
		case "type_parse_error":
			hints = append(hints, "Please ensure your response is valid JSON format")
		case "json_parse_error":
			hints = append(hints, "Please check your JSON syntax - there may be missing brackets, quotes, or commas")
		case "minimum_value_violation":
			hints = append(hints, fmt.Sprintf("The field '%s' must meet the minimum value requirement", extractFieldName(err.Path)))
		case "maximum_value_violation":
			hints = append(hints, fmt.Sprintf("The field '%s' exceeds the maximum allowed value", extractFieldName(err.Path)))
		case "min_length_violation":
			hints = append(hints, fmt.Sprintf("The field '%s' cannot be empty", extractFieldName(err.Path)))
		default:
			hints = append(hints, fmt.Sprintf("Please check the field '%s' - %s", extractFieldName(err.Path), err.Message))
		}
	}

	// Add general hints
	if len(validationResult.Errors) > 0 {
		hints = append(hints, "Please ensure your response follows the exact schema requirements")
	}

	return hints
}

// CreateValidationFailedStreamEvent creates a stream event for validation failure
func (h *ValidationRetryHandler) CreateValidationFailedStreamEvent(
	requestID string,
	seq int,
	model string,
	validationResult *ValidationResult,
	attempt int,
	willRetry bool,
) *types.StreamEvent {
	if validationResult == nil || len(validationResult.Errors) == 0 {
		return nil
	}

	// Use the first error for the event
	firstError := validationResult.Errors[0]

	eventData := types.ValidationFailedEvent{
		Path:        firstError.Path,
		Reason:      firstError.Message,
		SchemaError: firstError.SchemaError,
	}

	event := &types.StreamEvent{
		Type:      types.EventTypeValidationFailed,
		RequestID: requestID,
		Seq:       seq,
		Model:     model,
		Data:      eventData,
		Timestamp: time.Now(),
	}

	return event
}

// HandleValidationFailure processes a validation failure and determines next steps
func (h *ValidationRetryHandler) HandleValidationFailure(
	ctx context.Context,
	validationResult *ValidationResult,
	attempt int,
) *RetryResult {
	result := &RetryResult{
		Success:   false,
		Attempts:  attempt,
		LastError: validationResult,
	}

	// Check if we should retry
	if h.ShouldRetry(validationResult, attempt) {
		result.SystemHints = h.GenerateSystemHints(validationResult)
		result.ShouldFallback = false
		return result
	}

	// If we can't retry, suggest fallback
	result.ShouldFallback = true
	result.SystemHints = []string{
		"Validation failed after maximum retry attempts",
		"Consider using a different model or adjusting the schema requirements",
	}

	return result
}

// isRetryableError determines if a validation error is worth retrying
func (h *ValidationRetryHandler) isRetryableError(err ValidationError) bool {
	switch err.Code {
	case "json_parse_error":
		return true // JSON syntax errors might be fixed on retry
	case "required_field_missing":
		return true // Missing fields might be added on retry
	case "type_parse_error":
		return true // Type errors might be fixed on retry
	case "min_length_violation":
		return true // Length violations might be fixed
	default:
		return false // Other errors are likely permanent
	}
}

// extractFieldName extracts the field name from a JSON path
func extractFieldName(path string) string {
	if path == "" || path == "$" {
		return "root"
	}

	// Simple extraction - in a full implementation this would be more sophisticated
	if len(path) > 2 && path[:2] == "$." {
		return path[2:]
	}

	return path
}

// FallbackStrategy represents different fallback strategies for validation failures
type FallbackStrategy string

const (
	FallbackStrategyNone             FallbackStrategy = "none"
	FallbackStrategyBestEffort       FallbackStrategy = "best_effort"
	FallbackStrategyDifferentModel   FallbackStrategy = "different_model"
	FallbackStrategySimplifiedSchema FallbackStrategy = "simplified_schema"
)

// FallbackConfig configures fallback behavior for validation failures
type FallbackConfig struct {
	Strategy            FallbackStrategy `json:"strategy"`
	MaxFallbackAttempts int              `json:"max_fallback_attempts"`
	FallbackModels      []string         `json:"fallback_models,omitempty"`
	SimplifySchema      bool             `json:"simplify_schema,omitempty"`
}

// FallbackHandler handles fallback logic when validation consistently fails
type FallbackHandler struct {
	config FallbackConfig
}

// NewFallbackHandler creates a new fallback handler
func NewFallbackHandler(config FallbackConfig) *FallbackHandler {
	return &FallbackHandler{
		config: config,
	}
}

// ShouldFallback determines if we should attempt a fallback strategy
func (f *FallbackHandler) ShouldFallback(retryResult *RetryResult) bool {
	return retryResult.ShouldFallback && f.config.Strategy != FallbackStrategyNone
}

// GetFallbackStrategy returns the appropriate fallback strategy
func (f *FallbackHandler) GetFallbackStrategy(validationResult *ValidationResult) FallbackStrategy {
	if f.config.Strategy == FallbackStrategyNone {
		return FallbackStrategyNone
	}

	// Analyze the validation errors to determine best fallback strategy
	if validationResult == nil {
		return f.config.Strategy
	}

	hasJSONErrors := false
	hasSchemaErrors := false

	for _, err := range validationResult.Errors {
		switch err.Code {
		case "json_parse_error":
			hasJSONErrors = true
		case "required_field_missing", "type_parse_error":
			hasSchemaErrors = true
		}
	}

	// If we have JSON parsing errors, try a different model
	if hasJSONErrors && len(f.config.FallbackModels) > 0 {
		return FallbackStrategyDifferentModel
	}

	// If we have schema errors, try best effort mode or simplified schema
	if hasSchemaErrors {
		if f.config.SimplifySchema {
			return FallbackStrategySimplifiedSchema
		}
		return FallbackStrategyBestEffort
	}

	return f.config.Strategy
}

// CreateFallbackRequest creates a modified request for fallback attempt
func (f *FallbackHandler) CreateFallbackRequest(
	originalRequest *types.ChatRequest,
	strategy FallbackStrategy,
	validationResult *ValidationResult,
) *types.ChatRequest {
	// Create a copy of the original request
	fallbackRequest := *originalRequest

	switch strategy {
	case FallbackStrategyBestEffort:
		// Switch to best effort validation mode
		if fallbackRequest.ResponseFormat == nil {
			fallbackRequest.ResponseFormat = make(map[string]interface{})
		}
		fallbackRequest.ResponseFormat["structured_mode"] = string(ValidationModeBestEffort)

	case FallbackStrategyDifferentModel:
		// Use a different model if available
		if len(f.config.FallbackModels) > 0 {
			fallbackRequest.Model = f.config.FallbackModels[0]
		}

	case FallbackStrategySimplifiedSchema:
		// Simplify the schema requirements (implementation would depend on specific schema)
		if fallbackRequest.ResponseFormat != nil {
			// Remove strict requirements
			delete(fallbackRequest.ResponseFormat, "required")
		}
		fallbackRequest.JSONMode = true // Use simple JSON mode instead

	default:
		// No changes for other strategies
	}

	return &fallbackRequest
}
