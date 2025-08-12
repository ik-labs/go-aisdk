package structured

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewRouterIntegration(t *testing.T) {
	retryConfig := DefaultRetryConfig()
	fallbackConfig := FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	}

	integration := NewRouterIntegration(retryConfig, fallbackConfig)

	assert.NotNil(t, integration)
	assert.NotNil(t, integration.retryHandler)
	assert.NotNil(t, integration.fallbackHandler)
}

func TestRouterIntegration_HandleValidationFailure_Retry(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
	}

	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Code:    "json_parse_error",
				Message: "Invalid JSON syntax",
			},
		},
	}

	decision, err := integration.HandleValidationFailure(ctx, originalRequest, validationResult, 1)

	require.NoError(t, err)
	assert.NotNil(t, decision)
	assert.Equal(t, ActionRetry, decision.Action)
	assert.NotEmpty(t, decision.SystemHints)
	assert.Equal(t, 2, decision.Attempt)
	assert.Contains(t, decision.Reason, "retrying with system hints")
}

func TestRouterIntegration_HandleValidationFailure_Fallback(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy:       FallbackStrategyDifferentModel,
		FallbackModels: []string{"gpt-3.5-turbo"},
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
	}

	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Code:    "json_parse_error",
				Message: "Invalid JSON syntax",
			},
		},
	}

	// Use attempt 3 to exceed retry limit
	decision, err := integration.HandleValidationFailure(ctx, originalRequest, validationResult, 3)

	require.NoError(t, err)
	assert.NotNil(t, decision)
	assert.Equal(t, ActionFallback, decision.Action)
	assert.NotNil(t, decision.FallbackRequest)
	assert.Equal(t, "gpt-3.5-turbo", decision.FallbackModel)
	assert.Contains(t, decision.Reason, "falling back")
}

func TestRouterIntegration_HandleValidationFailure_Fail(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyNone, // No fallback
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
	}

	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Code:    "permanent_error", // Non-retryable error
				Message: "Permanent validation failure",
			},
		},
	}

	decision, err := integration.HandleValidationFailure(ctx, originalRequest, validationResult, 1)

	require.NoError(t, err)
	assert.NotNil(t, decision)
	assert.Equal(t, ActionFail, decision.Action)
	assert.Contains(t, decision.Reason, "no viable fallback options")
}

func TestRouterIntegration_CreateValidationFailureEvents(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	})

	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Path:        "$.email",
				Code:        "required_field_missing",
				Message:     "Email is required",
				SchemaError: "Required field validation failed",
			},
		},
	}

	tests := []struct {
		name           string
		decision       *ValidationFailureDecision
		expectedEvents int
		expectedTypes  []string
	}{
		{
			name: "retry decision",
			decision: &ValidationFailureDecision{
				Action:      ActionRetry,
				SystemHints: []string{"Please include email field"},
				Attempt:     2,
				Reason:      "Retrying with hints",
			},
			expectedEvents: 2,
			expectedTypes:  []string{string(types.EventTypeValidationFailed), "validation_retry"},
		},
		{
			name: "fallback decision",
			decision: &ValidationFailureDecision{
				Action:        ActionFallback,
				FallbackModel: "gpt-3.5-turbo",
				Reason:        "Falling back to different model",
			},
			expectedEvents: 2,
			expectedTypes:  []string{string(types.EventTypeValidationFailed), "validation_fallback"},
		},
		{
			name: "fail decision",
			decision: &ValidationFailureDecision{
				Action: ActionFail,
				Reason: "No more options",
			},
			expectedEvents: 2,
			expectedTypes:  []string{string(types.EventTypeValidationFailed), string(types.EventTypeError)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := integration.CreateValidationFailureEvents(
				"req-123",
				"gpt-4",
				validationResult,
				tt.decision,
			)

			assert.Len(t, events, tt.expectedEvents)

			for i, expectedType := range tt.expectedTypes {
				assert.Equal(t, expectedType, string(events[i].Type))
				assert.Equal(t, "req-123", events[i].RequestID)
				assert.Equal(t, "gpt-4", events[i].Model)
			}
		})
	}
}

func TestRouterIntegration_ProcessStructuredResponse_Success(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
	}

	response := &types.ChatResponse{
		ID:    "resp-123",
		Model: "gpt-4",
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{
						Type: "text",
						Data: "This is a long enough response for validation to pass",
					},
				},
			},
		},
		Metadata: types.ResponseMetadata{
			RequestID: "req-123",
		},
	}

	config := &StructuredOutputConfig{
		Mode: ValidationModeStrict,
	}

	result, err := integration.ProcessStructuredResponse(ctx, originalRequest, response, config, 1)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.True(t, result.IsValidationSuccessful())
	assert.False(t, result.ShouldRetry())
	assert.False(t, result.ShouldFallback())
	assert.Nil(t, result.Decision)
	assert.Empty(t, result.Events)
}

func TestRouterIntegration_ProcessStructuredResponse_ValidationFailure(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
	}

	response := &types.ChatResponse{
		ID:    "resp-123",
		Model: "gpt-4",
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{
						Type: "text",
						Data: "Short", // This will trigger validation failure
					},
				},
			},
		},
		Metadata: types.ResponseMetadata{
			RequestID: "req-123",
		},
	}

	config := &StructuredOutputConfig{
		Mode: ValidationModeStrict,
	}

	result, err := integration.ProcessStructuredResponse(ctx, originalRequest, response, config, 1)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.False(t, result.IsValidationSuccessful())
	assert.True(t, result.ShouldRetry()) // Should retry on first attempt
	assert.NotNil(t, result.Decision)
	assert.Equal(t, ActionRetry, result.Decision.Action)
	assert.NotEmpty(t, result.Events)
}

func TestRouterIntegration_ProcessStructuredResponse_NoConfig(t *testing.T) {
	integration := NewRouterIntegration(DefaultRetryConfig(), FallbackConfig{
		Strategy: FallbackStrategyBestEffort,
	})

	ctx := context.Background()
	originalRequest := &types.ChatRequest{
		Model: "gpt-4",
	}

	response := &types.ChatResponse{
		ID:    "resp-123",
		Model: "gpt-4",
	}

	result, err := integration.ProcessStructuredResponse(ctx, originalRequest, response, nil, 1)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.True(t, result.IsValidationSuccessful())
	assert.False(t, result.ShouldRetry())
	assert.False(t, result.ShouldFallback())
}

func TestProcessedResponse_Methods(t *testing.T) {
	// Test ShouldRetry
	retryResponse := &ProcessedResponse{
		Decision: &ValidationFailureDecision{
			Action: ActionRetry,
		},
	}
	assert.True(t, retryResponse.ShouldRetry())
	assert.False(t, retryResponse.ShouldFallback())

	// Test ShouldFallback
	fallbackResponse := &ProcessedResponse{
		Decision: &ValidationFailureDecision{
			Action: ActionFallback,
			FallbackRequest: &types.ChatRequest{
				Model: "fallback-model",
			},
		},
	}
	assert.False(t, fallbackResponse.ShouldRetry())
	assert.True(t, fallbackResponse.ShouldFallback())
	assert.NotNil(t, fallbackResponse.GetFallbackRequest())
	assert.Equal(t, "fallback-model", fallbackResponse.GetFallbackRequest().Model)

	// Test successful validation
	successResponse := &ProcessedResponse{
		ValidationResult: &ValidationResult{
			Valid: true,
		},
	}
	assert.True(t, successResponse.IsValidationSuccessful())
	assert.False(t, successResponse.ShouldRetry())
	assert.False(t, successResponse.ShouldFallback())
	assert.Nil(t, successResponse.GetFallbackRequest())
	assert.Empty(t, successResponse.GetSystemHints())

	// Test with system hints
	hintResponse := &ProcessedResponse{
		Decision: &ValidationFailureDecision{
			SystemHints: []string{"hint1", "hint2"},
		},
	}
	assert.Equal(t, []string{"hint1", "hint2"}, hintResponse.GetSystemHints())
}
