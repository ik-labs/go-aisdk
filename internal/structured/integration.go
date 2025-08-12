package structured

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/example/go-ai-sdk/internal/types"
)

// StructuredRequest extends ChatRequest with structured output validation
type StructuredRequest struct {
	types.ChatRequest
	StructuredOutput *StructuredOutputConfig `json:"structured_output,omitempty"`
}

// StructuredOutputConfig configures structured output validation
type StructuredOutputConfig struct {
	Schema         map[string]interface{} `json:"schema,omitempty"`
	Mode           ValidationMode         `json:"mode"`
	RetryOnFailure bool                   `json:"retry_on_failure,omitempty"`
	MaxRetries     int                    `json:"max_retries,omitempty"`
}

// StructuredResponse extends ChatResponse with validation results
type StructuredResponse struct {
	types.ChatResponse
	ValidationResult *ValidationResult `json:"validation_result,omitempty"`
	StructuredData   interface{}       `json:"structured_data,omitempty"`
}

// StructuredStreamEvent represents a streaming event with structured output validation
type StructuredStreamEvent struct {
	types.StreamEvent
	ValidationResult *ValidationResult `json:"validation_result,omitempty"`
	StructuredData   interface{}       `json:"structured_data,omitempty"`
}

// ValidatedContent represents content that has been validated against a schema
type ValidatedContent struct {
	Raw              json.RawMessage   `json:"raw"`
	Structured       interface{}       `json:"structured,omitempty"`
	ValidationResult *ValidationResult `json:"validation_result"`
	Schema           interface{}       `json:"schema,omitempty"`
}

// StructuredOutputProcessor handles structured output validation for requests and responses
type StructuredOutputProcessor struct {
	validators map[string]interface{} // map of schema hash to validator
}

// NewStructuredOutputProcessor creates a new processor
func NewStructuredOutputProcessor() *StructuredOutputProcessor {
	return &StructuredOutputProcessor{
		validators: make(map[string]interface{}),
	}
}

// ProcessResponse validates a response against structured output requirements
func (p *StructuredOutputProcessor) ProcessResponse(ctx context.Context, response *types.ChatResponse, config *StructuredOutputConfig) (*StructuredResponse, error) {
	if config == nil {
		// No structured output required, return as-is
		return &StructuredResponse{
			ChatResponse: *response,
		}, nil
	}

	structuredResp := &StructuredResponse{
		ChatResponse: *response,
	}

	// Extract content from the last message (assuming it's the AI response)
	if len(response.Messages) == 0 {
		return structuredResp, nil
	}

	lastMessage := response.Messages[len(response.Messages)-1]
	if len(lastMessage.Content) == 0 {
		return structuredResp, nil
	}

	// For now, assume the content is text that should be validated as JSON
	// In a real implementation, this would be more sophisticated
	var contentText string
	for _, content := range lastMessage.Content {
		if textContent, ok := content.Data.(string); ok {
			contentText += textContent
		}
	}

	if contentText == "" {
		return structuredResp, nil
	}

	// Validate the content (this is a simplified implementation)
	// In practice, you'd use the actual schema and validation logic
	validationResult := &ValidationResult{
		Valid: true, // Placeholder - would do real validation here
	}

	structuredResp.ValidationResult = validationResult

	// If validation failed and retry is enabled, we could trigger a retry here
	// This would typically be handled at a higher level (router/policy engine)
	if !validationResult.Valid && config.RetryOnFailure {
		return structuredResp, &types.APIError{
			Code:    types.ErrValidationFailed,
			Message: "Structured output validation failed",
			Data: types.ErrorData{
				Details: map[string]interface{}{
					"validation_errors": validationResult.Errors,
					"retry_suggested":   true,
				},
			},
		}
	}

	return structuredResp, nil
}

// ProcessStreamEvent validates a streaming event for structured output
func (p *StructuredOutputProcessor) ProcessStreamEvent(ctx context.Context, event *types.StreamEvent, config *StructuredOutputConfig) (*StructuredStreamEvent, error) {
	structuredEvent := &StructuredStreamEvent{
		StreamEvent: *event,
	}

	if config == nil {
		return structuredEvent, nil
	}

	// Handle different event types
	switch event.Type {
	case types.EventTypeToken:
		// For token events, we might want to do partial validation
		// This is where we'd integrate with ValidatePartial
		if tokenData, ok := event.Data.(types.TokenEvent); ok {
			// Accumulate tokens and validate partially
			// This is a simplified implementation
			_ = tokenData // Use the token data for partial validation
		}

	case types.EventTypeDone:
		// Final validation when stream is complete
		// This is where we'd do the final structured output validation

	case types.EventTypeValidationFailed:
		// Handle validation failure events
		if validationData, ok := event.Data.(types.ValidationFailedEvent); ok {
			structuredEvent.ValidationResult = &ValidationResult{
				Valid: false,
				Errors: []ValidationError{{
					Path:        validationData.Path,
					Message:     validationData.Reason,
					SchemaError: validationData.SchemaError,
					Code:        "stream_validation_failed",
				}},
			}
		}
	}

	return structuredEvent, nil
}

// CreateValidationFailedEvent creates a validation failed stream event
func CreateValidationFailedEvent(requestID string, seq int, model string, validationResult *ValidationResult) *types.StreamEvent {
	if validationResult == nil || len(validationResult.Errors) == 0 {
		return nil
	}

	// Use the first error for the event (could be enhanced to include all errors)
	firstError := validationResult.Errors[0]

	return &types.StreamEvent{
		Type:      types.EventTypeValidationFailed,
		RequestID: requestID,
		Seq:       seq,
		Model:     model,
		Data: types.ValidationFailedEvent{
			Path:        firstError.Path,
			Reason:      firstError.Message,
			SchemaError: firstError.SchemaError,
		},
	}
}

// ExtractStructuredOutputConfig extracts structured output configuration from a request
func ExtractStructuredOutputConfig(req *types.ChatRequest) *StructuredOutputConfig {
	// Check if the request has structured output configuration
	// This could be in metadata, response_format, or a custom field

	if req.ResponseFormat != nil {
		if mode, ok := req.ResponseFormat["structured_mode"].(string); ok {
			config := &StructuredOutputConfig{
				Mode: ValidationMode(mode),
			}

			if schema, ok := req.ResponseFormat["schema"].(map[string]interface{}); ok {
				config.Schema = schema
			}

			if retry, ok := req.ResponseFormat["retry_on_failure"].(bool); ok {
				config.RetryOnFailure = retry
			}

			if maxRetries, ok := req.ResponseFormat["max_retries"].(float64); ok {
				config.MaxRetries = int(maxRetries)
			}

			return config
		}
	}

	// Check JSONMode as a fallback
	if req.JSONMode {
		return &StructuredOutputConfig{
			Mode:           ValidationModeBestEffort,
			RetryOnFailure: false,
		}
	}

	return nil
}

// ValidateWithRetry performs validation with retry logic
func ValidateWithRetry[T any](data []byte, mode ValidationMode, maxRetries int) (*T, *ValidationResult, error) {
	validator, err := NewStructuredOutput[T](mode)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create validator: %w", err)
	}

	var lastResult *ValidationResult

	for attempt := 0; attempt <= maxRetries; attempt++ {
		result, validation := validator.Validate(data)
		lastResult = validation

		if validation.Valid {
			return result, validation, nil
		}

		// If this isn't the last attempt, we could modify the data or add hints
		// For now, we just retry with the same data
		if attempt < maxRetries {
			// In a real implementation, you might add system hints or modify the prompt
			continue
		}
	}

	return nil, lastResult, fmt.Errorf("validation failed after %d attempts", maxRetries+1)
}
