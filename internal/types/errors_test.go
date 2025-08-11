package types

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *APIError
		expected string
	}{
		{
			name: "with request ID",
			err: &APIError{
				Code:      ErrInvalidParams,
				Message:   "test message",
				RequestID: "req_123",
			},
			expected: "[req_123] invalid_params: test message",
		},
		{
			name: "without request ID",
			err: &APIError{
				Code:    ErrAuthFailed,
				Message: "auth failed",
			},
			expected: "auth_failed: auth failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.err.Error())
		})
	}
}

func TestAPIError_Is(t *testing.T) {
	err1 := &APIError{Code: ErrInvalidParams, Message: "test"}
	err2 := &APIError{Code: ErrInvalidParams, Message: "different message"}
	err3 := &APIError{Code: ErrAuthFailed, Message: "test"}

	assert.True(t, errors.Is(err1, err2))
	assert.False(t, errors.Is(err1, err3))
	assert.True(t, errors.Is(err1, ErrInvalidParamsError))
}

func TestAPIError_As(t *testing.T) {
	originalErr := &APIError{
		Code:    ErrRateLimited,
		Message: "rate limited",
		Data: ErrorData{
			RetryAfterMS: 1000,
		},
	}

	var apiErr *APIError
	require.True(t, errors.As(originalErr, &apiErr))
	assert.Equal(t, ErrRateLimited, apiErr.Code)
	assert.Equal(t, "rate limited", apiErr.Message)
	assert.Equal(t, 1000, apiErr.Data.RetryAfterMS)
}

func TestAPIError_IsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      *APIError
		expected bool
	}{
		{
			name:     "temporary error",
			err:      &APIError{Code: ErrTimeout, Temporary: true},
			expected: true,
		},
		{
			name:     "rate limited",
			err:      &APIError{Code: ErrRateLimited},
			expected: true,
		},
		{
			name:     "provider unavailable",
			err:      &APIError{Code: ErrProviderUnavailable},
			expected: true,
		},
		{
			name:     "auth failed",
			err:      &APIError{Code: ErrAuthFailed},
			expected: false,
		},
		{
			name:     "invalid params",
			err:      &APIError{Code: ErrInvalidParams},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.err.IsRetryable())
		})
	}
}

func TestIsErrorCode(t *testing.T) {
	err := &APIError{Code: ErrRateLimited, Message: "test"}
	
	assert.True(t, IsErrorCode(err, ErrRateLimited))
	assert.False(t, IsErrorCode(err, ErrAuthFailed))
	
	// Test with non-APIError
	regularErr := errors.New("regular error")
	assert.False(t, IsErrorCode(regularErr, ErrRateLimited))
}

func TestIsRetryableError(t *testing.T) {
	retryableErr := &APIError{Code: ErrRateLimited}
	nonRetryableErr := &APIError{Code: ErrAuthFailed}
	regularErr := errors.New("regular error")
	
	assert.True(t, IsRetryableError(retryableErr))
	assert.False(t, IsRetryableError(nonRetryableErr))
	assert.False(t, IsRetryableError(regularErr))
}

func TestNewAPIError(t *testing.T) {
	err := NewAPIError(ErrInvalidParams, "test message")
	
	assert.Equal(t, ErrInvalidParams, err.Code)
	assert.Equal(t, "test message", err.Message)
	assert.Nil(t, err.cause)
}

func TestNewAPIErrorWithCause(t *testing.T) {
	cause := errors.New("underlying error")
	err := NewAPIErrorWithCause(ErrProviderUnavailable, "provider error", cause)
	
	assert.Equal(t, ErrProviderUnavailable, err.Code)
	assert.Equal(t, "provider error", err.Message)
	assert.Equal(t, cause, err.Unwrap())
}

func TestWrapError(t *testing.T) {
	originalErr := errors.New("original error")
	wrappedErr := WrapError(ErrTimeout, "timeout occurred", originalErr)
	
	assert.Equal(t, ErrTimeout, wrappedErr.Code)
	assert.Equal(t, "timeout occurred", wrappedErr.Message)
	assert.Equal(t, originalErr, wrappedErr.Unwrap())
}