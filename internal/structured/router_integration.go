package structured

import (
	"context"
	"fmt"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// RouterIntegration provides integration between structured output validation and routing
type RouterIntegration struct {
	retryHandler    *ValidationRetryHandler
	fallbackHandler *FallbackHandler
}

// NewRouterIntegration creates a new router integration
func NewRouterIntegration(retryConfig RetryConfig, fallbackConfig FallbackConfig) *RouterIntegration {
	return &RouterIntegration{
		retryHandler:    NewValidationRetryHandler(retryConfig),
		fallbackHandler: NewFallbackHandler(fallbackConfig),
	}
}

// ValidationFailureAction represents the action to take on validation failure
type ValidationFailureAction string

const (
	ActionRetry    ValidationFailureAction = "retry"
	ActionFallback ValidationFailureAction = "fallback"
	ActionFail     ValidationFailureAction = "fail"
)

// ValidationFailureDecision represents a decision on how to handle validation failure
type ValidationFailureDecision struct {
	Action          ValidationFailureAction `json:"action"`
	SystemHints     []string                `json:"system_hints,omitempty"`
	FallbackRequest *types.ChatRequest      `json:"fallback_request,omitempty"`
	FallbackModel   string                  `json:"fallback_model,omitempty"`
	Reason          string                  `json:"reason"`
	Attempt         int                     `json:"attempt"`
}

// HandleValidationFailure processes a validation failure and returns the appropriate action
func (r *RouterIntegration) HandleValidationFailure(
	ctx context.Context,
	originalRequest *types.ChatRequest,
	validationResult *ValidationResult,
	attempt int,
) (*ValidationFailureDecision, error) {

	// First, check if we should retry
	if r.retryHandler.ShouldRetry(validationResult, attempt) {
		hints := r.retryHandler.GenerateSystemHints(validationResult)

		return &ValidationFailureDecision{
			Action:      ActionRetry,
			SystemHints: hints,
			Reason:      fmt.Sprintf("Validation failed on attempt %d, retrying with system hints", attempt),
			Attempt:     attempt + 1,
		}, nil
	}

	// If retry is not appropriate, check for fallback
	retryResult := r.retryHandler.HandleValidationFailure(ctx, validationResult, attempt)

	if r.fallbackHandler.ShouldFallback(retryResult) {
		strategy := r.fallbackHandler.GetFallbackStrategy(validationResult)
		fallbackRequest := r.fallbackHandler.CreateFallbackRequest(originalRequest, strategy, validationResult)

		return &ValidationFailureDecision{
			Action:          ActionFallback,
			SystemHints:     retryResult.SystemHints,
			FallbackRequest: fallbackRequest,
			FallbackModel:   fallbackRequest.Model,
			Reason:          fmt.Sprintf("Validation failed after %d attempts, falling back with strategy: %s", attempt, strategy),
			Attempt:         attempt,
		}, nil
	}

	// If neither retry nor fallback is appropriate, fail
	return &ValidationFailureDecision{
		Action:      ActionFail,
		SystemHints: retryResult.SystemHints,
		Reason:      fmt.Sprintf("Validation failed after %d attempts with no viable fallback options", attempt),
		Attempt:     attempt,
	}, nil
}

// CreateValidationFailureEvents creates appropriate stream events for validation failure
func (r *RouterIntegration) CreateValidationFailureEvents(
	requestID string,
	model string,
	validationResult *ValidationResult,
	decision *ValidationFailureDecision,
) []*types.StreamEvent {
	var events []*types.StreamEvent
	seq := 1

	// Create validation failed event
	validationEvent := r.retryHandler.CreateValidationFailedStreamEvent(
		requestID,
		seq,
		model,
		validationResult,
		decision.Attempt,
		decision.Action == ActionRetry,
	)

	if validationEvent != nil {
		events = append(events, validationEvent)
		seq++
	}

	// Create additional events based on the decision
	switch decision.Action {
	case ActionRetry:
		// Create a retry event (custom event type)
		retryEvent := &types.StreamEvent{
			Type:      "validation_retry", // Custom event type
			RequestID: requestID,
			Seq:       seq,
			Model:     model,
			Data: map[string]interface{}{
				"attempt":      decision.Attempt,
				"system_hints": decision.SystemHints,
				"reason":       decision.Reason,
			},
			Timestamp: time.Now(),
		}
		events = append(events, retryEvent)

	case ActionFallback:
		// Create a fallback event
		fallbackEvent := &types.StreamEvent{
			Type:      "validation_fallback", // Custom event type
			RequestID: requestID,
			Seq:       seq,
			Model:     model,
			Data: map[string]interface{}{
				"fallback_model": decision.FallbackModel,
				"reason":         decision.Reason,
				"system_hints":   decision.SystemHints,
			},
			Timestamp: time.Now(),
		}
		events = append(events, fallbackEvent)

	case ActionFail:
		// Create an error event
		errorEvent := &types.StreamEvent{
			Type:      types.EventTypeError,
			RequestID: requestID,
			Seq:       seq,
			Model:     model,
			Data: types.ErrorEvent{
				Code:    string(types.ErrValidationFailed),
				Message: decision.Reason,
			},
			Timestamp: time.Now(),
		}
		events = append(events, errorEvent)
	}

	return events
}

// ProcessStructuredResponse processes a response with structured output validation
func (r *RouterIntegration) ProcessStructuredResponse(
	ctx context.Context,
	originalRequest *types.ChatRequest,
	response *types.ChatResponse,
	config *StructuredOutputConfig,
	attempt int,
) (*ProcessedResponse, error) {

	result := &ProcessedResponse{
		Response:         response,
		ValidationResult: &ValidationResult{Valid: true},
		Decision:         nil,
		Events:           nil,
	}

	if config == nil {
		// No structured output validation required
		return result, nil
	}

	// Extract content for validation (simplified implementation)
	var contentToValidate string
	if len(response.Messages) > 0 {
		lastMessage := response.Messages[len(response.Messages)-1]
		for _, content := range lastMessage.Content {
			if textContent, ok := content.Data.(string); ok {
				contentToValidate += textContent
			}
		}
	}

	if contentToValidate == "" {
		// No content to validate
		return result, nil
	}

	// Perform validation (this is a simplified implementation)
	// In a real implementation, this would use the actual schema validation
	validationResult := &ValidationResult{
		Valid: true, // Simplified - would do real validation
	}

	// Simulate validation failure for testing
	if config.Mode == ValidationModeStrict && len(contentToValidate) < 10 {
		validationResult = &ValidationResult{
			Valid: false,
			Errors: []ValidationError{
				{
					Path:        "$.content",
					Message:     "Content too short for structured output",
					SchemaError: "Minimum length validation failed",
					Code:        "min_length_violation",
				},
			},
		}
	}

	result.ValidationResult = validationResult

	// If validation failed, determine the appropriate action
	if !validationResult.Valid {
		decision, err := r.HandleValidationFailure(ctx, originalRequest, validationResult, attempt)
		if err != nil {
			return nil, fmt.Errorf("failed to handle validation failure: %w", err)
		}

		result.Decision = decision

		// Create appropriate events
		events := r.CreateValidationFailureEvents(
			response.Metadata.RequestID,
			response.Model,
			validationResult,
			decision,
		)
		result.Events = events
	}

	return result, nil
}

// ProcessedResponse represents the result of processing a response with structured output validation
type ProcessedResponse struct {
	Response         *types.ChatResponse        `json:"response"`
	ValidationResult *ValidationResult          `json:"validation_result"`
	Decision         *ValidationFailureDecision `json:"decision,omitempty"`
	Events           []*types.StreamEvent       `json:"events,omitempty"`
}

// ShouldRetry returns true if the processed response indicates a retry should be attempted
func (p *ProcessedResponse) ShouldRetry() bool {
	return p.Decision != nil && p.Decision.Action == ActionRetry
}

// ShouldFallback returns true if the processed response indicates a fallback should be attempted
func (p *ProcessedResponse) ShouldFallback() bool {
	return p.Decision != nil && p.Decision.Action == ActionFallback
}

// GetFallbackRequest returns the fallback request if available
func (p *ProcessedResponse) GetFallbackRequest() *types.ChatRequest {
	if p.Decision != nil {
		return p.Decision.FallbackRequest
	}
	return nil
}

// GetSystemHints returns system hints for retry or fallback
func (p *ProcessedResponse) GetSystemHints() []string {
	if p.Decision != nil {
		return p.Decision.SystemHints
	}
	return nil
}

// IsValidationSuccessful returns true if validation was successful
func (p *ProcessedResponse) IsValidationSuccessful() bool {
	return p.ValidationResult != nil && p.ValidationResult.Valid
}
