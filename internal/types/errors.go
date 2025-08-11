package types

import (
	"errors"
	"fmt"
)

// ErrorCode represents standardized error codes
type ErrorCode string

const (
	ErrInvalidParams       ErrorCode = "invalid_params"
	ErrAuthFailed         ErrorCode = "auth_failed"
	ErrRateLimited        ErrorCode = "rate_limited"
	ErrProviderUnavailable ErrorCode = "provider_unavailable"
	ErrTimeout            ErrorCode = "timeout"
	ErrValidationFailed   ErrorCode = "validation_failed"
	ErrPolicyViolation    ErrorCode = "policy_violation"
	ErrBudgetExceeded     ErrorCode = "budget_exceeded"
	ErrRequestTooLarge    ErrorCode = "request_too_large"
)

// ErrorData holds additional error context
type ErrorData struct {
	RetryAfterMS int                    `json:"retry_after_ms,omitempty"`
	Details      map[string]interface{} `json:"details,omitempty"`
	Provider     string                 `json:"provider,omitempty"`
	Model        string                 `json:"model,omitempty"`
}

// APIError represents a standardized API error
type APIError struct {
	Code      ErrorCode `json:"code"`
	Message   string    `json:"message"`
	Data      ErrorData `json:"data,omitempty"`
	RequestID string    `json:"request_id"`
	Temporary bool      `json:"temporary"`
	cause     error     // internal cause, not serialized
}

// Error implements the error interface
func (e *APIError) Error() string {
	if e.RequestID != "" {
		return fmt.Sprintf("[%s] %s: %s", e.RequestID, e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the underlying cause
func (e *APIError) Unwrap() error {
	return e.cause
}

// Is implements error comparison for sentinel errors
func (e *APIError) Is(target error) bool {
	if t, ok := target.(*APIError); ok {
		return e.Code == t.Code
	}
	return false
}

// As implements error type assertion
func (e *APIError) As(target interface{}) bool {
	if t, ok := target.(**APIError); ok {
		*t = e
		return true
	}
	return false
}

// IsRetryable returns true if the error is retryable
func (e *APIError) IsRetryable() bool {
	return e.Temporary || e.Code == ErrRateLimited || e.Code == ErrProviderUnavailable || e.Code == ErrTimeout
}

// Sentinel errors for common error conditions
var (
	ErrInvalidParamsError       = &APIError{Code: ErrInvalidParams, Message: "Invalid parameters"}
	ErrAuthFailedError         = &APIError{Code: ErrAuthFailed, Message: "Authentication failed"}
	ErrRateLimitedError        = &APIError{Code: ErrRateLimited, Message: "Rate limit exceeded", Temporary: true}
	ErrProviderUnavailableError = &APIError{Code: ErrProviderUnavailable, Message: "Provider unavailable", Temporary: true}
	ErrTimeoutError            = &APIError{Code: ErrTimeout, Message: "Request timeout", Temporary: true}
	ErrValidationFailedError   = &APIError{Code: ErrValidationFailed, Message: "Validation failed"}
	ErrPolicyViolationError    = &APIError{Code: ErrPolicyViolation, Message: "Policy violation"}
	ErrBudgetExceededError     = &APIError{Code: ErrBudgetExceeded, Message: "Budget exceeded"}
	ErrRequestTooLargeError    = &APIError{Code: ErrRequestTooLarge, Message: "Request too large"}
)

// NewAPIError creates a new API error with the given code and message
func NewAPIError(code ErrorCode, message string) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
	}
}

// NewAPIErrorWithCause creates a new API error with an underlying cause
func NewAPIErrorWithCause(code ErrorCode, message string, cause error) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
		cause:   cause,
	}
}

// WrapError wraps an existing error as an API error
func WrapError(code ErrorCode, message string, err error) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
		cause:   err,
	}
}

// IsErrorCode checks if an error has a specific error code
func IsErrorCode(err error, code ErrorCode) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == code
	}
	return false
}

// IsRetryableError checks if an error is retryable
func IsRetryableError(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.IsRetryable()
	}
	return false
}