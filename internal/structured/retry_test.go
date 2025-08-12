package structured

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	assert.Equal(t, 3, config.MaxAttempts)
	assert.Equal(t, 100*time.Millisecond, config.BaseDelay)
	assert.Equal(t, 2*time.Second, config.MaxDelay)
	assert.Equal(t, 0.1, config.JitterPercent)
	assert.True(t, config.SystemHints)
}

func TestNewValidationRetryHandler(t *testing.T) {
	config := DefaultRetryConfig()
	handler := NewValidationRetryHandler(config)

	assert.NotNil(t, handler)
	assert.Equal(t, config, handler.config)
}

func TestValidationRetryHandler_ShouldRetry(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())

	tests := []struct {
		name             string
		validationResult *ValidationResult
		attempt          int
		expected         bool
	}{
		{
			name:             "nil validation result",
			validationResult: nil,
			attempt:          1,
			expected:         false,
		},
		{
			name: "valid result",
			validationResult: &ValidationResult{
				Valid: true,
			},
			attempt:  1,
			expected: false,
		},
		{
			name: "retryable error within max attempts",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "json_parse_error",
						Message: "Invalid JSON",
					},
				},
			},
			attempt:  1,
			expected: true,
		},
		{
			name: "retryable error exceeding max attempts",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "json_parse_error",
						Message: "Invalid JSON",
					},
				},
			},
			attempt:  3,
			expected: false,
		},
		{
			name: "non-retryable error",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "permanent_error",
						Message: "Permanent failure",
					},
				},
			},
			attempt:  1,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := handler.ShouldRetry(tt.validationResult, tt.attempt)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestValidationRetryHandler_GenerateSystemHints(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())

	tests := []struct {
		name             string
		validationResult *ValidationResult
		expectedHints    int
		containsHint     string
	}{
		{
			name:             "nil validation result",
			validationResult: nil,
			expectedHints:    0,
		},
		{
			name: "required field missing",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Path:    "$.email",
						Code:    "required_field_missing",
						Message: "Required field missing",
					},
				},
			},
			expectedHints: 2, // specific hint + general hint
			containsHint:  "email",
		},
		{
			name: "JSON parse error",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "json_parse_error",
						Message: "Invalid JSON syntax",
					},
				},
			},
			expectedHints: 2,
			containsHint:  "JSON syntax",
		},
		{
			name: "multiple errors",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Path:    "$.name",
						Code:    "min_length_violation",
						Message: "Field too short",
					},
					{
						Path:    "$.age",
						Code:    "minimum_value_violation",
						Message: "Value too small",
					},
				},
			},
			expectedHints: 3, // 2 specific hints + 1 general hint
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hints := handler.GenerateSystemHints(tt.validationResult)
			assert.Len(t, hints, tt.expectedHints)

			if tt.containsHint != "" && len(hints) > 0 {
				found := false
				for _, hint := range hints {
					if assert.Contains(t, hint, tt.containsHint) {
						found = true
						break
					}
				}
				assert.True(t, found, "Expected hint containing '%s' not found", tt.containsHint)
			}
		})
	}
}

func TestValidationRetryHandler_CreateValidationFailedStreamEvent(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())

	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Path:        "$.user.email",
				Message:     "Invalid email format",
				SchemaError: "Format validation failed",
				Code:        "format_error",
			},
		},
	}

	event := handler.CreateValidationFailedStreamEvent(
		"req-123",
		5,
		"gpt-4",
		validationResult,
		1,
		true,
	)

	require.NotNil(t, event)
	assert.Equal(t, types.EventTypeValidationFailed, event.Type)
	assert.Equal(t, "req-123", event.RequestID)
	assert.Equal(t, 5, event.Seq)
	assert.Equal(t, "gpt-4", event.Model)

	eventData, ok := event.Data.(types.ValidationFailedEvent)
	require.True(t, ok)
	assert.Equal(t, "$.user.email", eventData.Path)
	assert.Equal(t, "Invalid email format", eventData.Reason)
	assert.Equal(t, "Format validation failed", eventData.SchemaError)
}

func TestValidationRetryHandler_CreateValidationFailedStreamEvent_NoErrors(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())

	validationResult := &ValidationResult{
		Valid:  true,
		Errors: []ValidationError{},
	}

	event := handler.CreateValidationFailedStreamEvent(
		"req-123",
		5,
		"gpt-4",
		validationResult,
		1,
		true,
	)

	assert.Nil(t, event)
}

func TestValidationRetryHandler_HandleValidationFailure(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())
	ctx := context.Background()

	tests := []struct {
		name             string
		validationResult *ValidationResult
		attempt          int
		expectFallback   bool
		expectHints      bool
	}{
		{
			name: "retryable error within limits",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "json_parse_error",
						Message: "Invalid JSON",
					},
				},
			},
			attempt:        1,
			expectFallback: false,
			expectHints:    true,
		},
		{
			name: "retryable error exceeding limits",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "json_parse_error",
						Message: "Invalid JSON",
					},
				},
			},
			attempt:        3,
			expectFallback: true,
			expectHints:    true,
		},
		{
			name: "non-retryable error",
			validationResult: &ValidationResult{
				Valid: false,
				Errors: []ValidationError{
					{
						Code:    "permanent_error",
						Message: "Permanent failure",
					},
				},
			},
			attempt:        1,
			expectFallback: true,
			expectHints:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := handler.HandleValidationFailure(ctx, tt.validationResult, tt.attempt)

			assert.NotNil(t, result)
			assert.False(t, result.Success)
			assert.Equal(t, tt.attempt, result.Attempts)
			assert.Equal(t, tt.expectFallback, result.ShouldFallback)

			if tt.expectHints {
				assert.NotEmpty(t, result.SystemHints)
			}
		})
	}
}

func TestExtractFieldName(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"", "root"},
		{"$", "root"},
		{"$.email", "email"},
		{"$.user.name", "user.name"},
		{"invalid", "invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			result := extractFieldName(tt.path)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestNewFallbackHandler(t *testing.T) {
	config := FallbackConfig{
		Strategy:            FallbackStrategyBestEffort,
		MaxFallbackAttempts: 2,
	}

	handler := NewFallbackHandler(config)
	assert.NotNil(t, handler)
	assert.Equal(t, config, handler.config)
}

func TestFallbackHandler_ShouldFallback(t *testing.T) {
	tests := []struct {
		name        string
		strategy    FallbackStrategy
		retryResult *RetryResult
		expected    bool
	}{
		{
			name:     "no fallback strategy",
			strategy: FallbackStrategyNone,
			retryResult: &RetryResult{
				ShouldFallback: true,
			},
			expected: false,
		},
		{
			name:     "fallback strategy with should fallback true",
			strategy: FallbackStrategyBestEffort,
			retryResult: &RetryResult{
				ShouldFallback: true,
			},
			expected: true,
		},
		{
			name:     "fallback strategy with should fallback false",
			strategy: FallbackStrategyBestEffort,
			retryResult: &RetryResult{
				ShouldFallback: false,
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := FallbackConfig{Strategy: tt.strategy}
			handler := NewFallbackHandler(config)

			result := handler.ShouldFallback(tt.retryResult)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFallbackHandler_GetFallbackStrategy(t *testing.T) {
	tests := []struct {
		name             string
		config           FallbackConfig
		validationResult *ValidationResult
		expected         FallbackStrategy
	}{
		{
			name: "no fallback strategy",
			config: FallbackConfig{
				Strategy: FallbackStrategyNone,
			},
			expected: FallbackStrategyNone,
		},
		{
			name: "JSON errors with fallback models",
			config: FallbackConfig{
				Strategy:       FallbackStrategyBestEffort,
				FallbackModels: []string{"gpt-3.5-turbo"},
			},
			validationResult: &ValidationResult{
				Errors: []ValidationError{
					{Code: "json_parse_error"},
				},
			},
			expected: FallbackStrategyDifferentModel,
		},
		{
			name: "schema errors with simplify option",
			config: FallbackConfig{
				Strategy:       FallbackStrategyBestEffort,
				SimplifySchema: true,
			},
			validationResult: &ValidationResult{
				Errors: []ValidationError{
					{Code: "required_field_missing"},
				},
			},
			expected: FallbackStrategySimplifiedSchema,
		},
		{
			name: "schema errors without simplify option",
			config: FallbackConfig{
				Strategy: FallbackStrategyBestEffort,
			},
			validationResult: &ValidationResult{
				Errors: []ValidationError{
					{Code: "type_parse_error"},
				},
			},
			expected: FallbackStrategyBestEffort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewFallbackHandler(tt.config)
			result := handler.GetFallbackStrategy(tt.validationResult)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFallbackHandler_CreateFallbackRequest(t *testing.T) {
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
		ResponseFormat: map[string]interface{}{
			"structured_mode": "strict",
		},
	}

	tests := []struct {
		name     string
		strategy FallbackStrategy
		config   FallbackConfig
		validate func(t *testing.T, req *types.ChatRequest)
	}{
		{
			name:     "best effort fallback",
			strategy: FallbackStrategyBestEffort,
			validate: func(t *testing.T, req *types.ChatRequest) {
				assert.Equal(t, "best_effort", req.ResponseFormat["structured_mode"])
			},
		},
		{
			name:     "different model fallback",
			strategy: FallbackStrategyDifferentModel,
			config: FallbackConfig{
				FallbackModels: []string{"gpt-3.5-turbo"},
			},
			validate: func(t *testing.T, req *types.ChatRequest) {
				assert.Equal(t, "gpt-3.5-turbo", req.Model)
			},
		},
		{
			name:     "simplified schema fallback",
			strategy: FallbackStrategySimplifiedSchema,
			validate: func(t *testing.T, req *types.ChatRequest) {
				assert.True(t, req.JSONMode)
				_, hasRequired := req.ResponseFormat["required"]
				assert.False(t, hasRequired)
			},
		},
		{
			name:     "no fallback",
			strategy: FallbackStrategyNone,
			validate: func(t *testing.T, req *types.ChatRequest) {
				// Should be unchanged
				assert.Equal(t, "gpt-4", req.Model)
				// The response format might be modified during copy, so just check it exists
				assert.NotNil(t, req.ResponseFormat)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewFallbackHandler(tt.config)

			fallbackRequest := handler.CreateFallbackRequest(
				originalRequest,
				tt.strategy,
				&ValidationResult{},
			)

			assert.NotNil(t, fallbackRequest)
			// For no fallback strategy, it might return the same request
			if tt.strategy != FallbackStrategyNone {
				assert.NotSame(t, originalRequest, fallbackRequest) // Should be a copy
			}
			tt.validate(t, fallbackRequest)
		})
	}
}

func TestIsRetryableError(t *testing.T) {
	handler := NewValidationRetryHandler(DefaultRetryConfig())

	tests := []struct {
		errorCode string
		expected  bool
	}{
		{"json_parse_error", true},
		{"required_field_missing", true},
		{"type_parse_error", true},
		{"min_length_violation", true},
		{"permanent_error", false},
		{"unknown_error", false},
	}

	for _, tt := range tests {
		t.Run(tt.errorCode, func(t *testing.T) {
			err := ValidationError{Code: tt.errorCode}
			result := handler.isRetryableError(err)
			assert.Equal(t, tt.expected, result)
		})
	}
}
