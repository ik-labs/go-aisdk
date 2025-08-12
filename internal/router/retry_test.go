package router

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// failingProvider simulates a provider that fails
type failingProvider struct {
	*mockProvider
	failCount int
	maxFails  int
}

func (f *failingProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	if f.failCount < f.maxFails {
		f.failCount++
		return nil, types.NewAPIError(types.ErrRateLimited, "Rate limited")
	}
	return &types.ChatResponse{}, nil
}

func (f *failingProvider) Stream(ctx context.Context, req types.ChatRequest) (provider.Stream, error) {
	if f.failCount < f.maxFails {
		f.failCount++
		return nil, types.NewAPIError(types.ErrRateLimited, "Rate limited")
	}
	return provider.NewStream(make(chan types.StreamEvent), nil), nil
}

func TestNewRetryableExecutor(t *testing.T) {
	router := NewRouter(nil)
	executor := NewRetryableExecutor(router, nil)

	if executor == nil {
		t.Fatal("Expected executor to be created")
	}

	if executor.router != router {
		t.Error("Expected router to be set")
	}

	if executor.circuitBreaker == nil {
		t.Error("Expected circuit breaker to be initialized")
	}
}

func TestExecuteWithRetrySuccess(t *testing.T) {
	router := NewRouter(nil)
	executor := NewRetryableExecutor(router, nil)

	// Add a working provider
	mockProv := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools: true,
		},
	}
	router.AddProvider("openai", mockProv)

	// Add a policy
	policy := &Policy{
		Name:     "default",
		Models:   []string{"gpt-4"},
		Priority: 1,
		RetryBudget: RetryConfig{
			MaxAttempts: 3,
			BaseDelay:   100 * time.Millisecond,
		},
	}
	router.AddPolicy(policy)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "test-req-123",
		},
	}

	ctx := context.Background()
	result, err := executor.ExecuteWithRetry(ctx, req, false)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if result == nil {
		t.Fatal("Expected result")
	}

	// Should be a ChatResponse
	if _, ok := result.(*types.ChatResponse); !ok {
		t.Errorf("Expected ChatResponse, got %T", result)
	}
}

func TestExecuteWithRetryAndFallback(t *testing.T) {
	router := NewRouter(nil)
	executor := NewRetryableExecutor(router, nil)

	// Add a failing provider
	failingProv := &failingProvider{
		mockProvider: &mockProvider{
			name:   "failing",
			models: []string{"gpt-4"},
			capabilities: provider.Capabilities{
				Tools: true,
			},
		},
		maxFails: 10, // Always fail
	}
	router.AddProvider("failing", failingProv)

	// Add a working fallback provider
	workingProv := &mockProvider{
		name:   "working",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools: true,
		},
	}
	router.AddProvider("working", workingProv)

	// Add a policy with fallback on rate limits
	policy := &Policy{
		Name:       "fallback-policy",
		Models:     []string{"gpt-4"},
		Priority:   1,
		FallbackOn: []ErrorType{ErrorTypeRateLimit},
		RetryBudget: RetryConfig{
			MaxAttempts: 2,
			BaseDelay:   10 * time.Millisecond, // Short delay for testing
		},
	}
	router.AddPolicy(policy)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "fallback-req-123",
		},
	}

	ctx := context.Background()
	result, err := executor.ExecuteWithRetry(ctx, req, false)

	if err != nil {
		t.Fatalf("Expected no error with fallback, got %v", err)
	}

	if result == nil {
		t.Fatal("Expected result from fallback")
	}
}

func TestCalculateBackoffDelay(t *testing.T) {
	executor := &RetryableExecutor{}

	tests := []struct {
		name     string
		attempt  int
		config   RetryConfig
		minDelay time.Duration
		maxDelay time.Duration
	}{
		{
			name:    "exponential backoff",
			attempt: 1,
			config: RetryConfig{
				BaseDelay: 100 * time.Millisecond,
				Backoff:   BackoffExponential,
			},
			minDelay: 100 * time.Millisecond,
			maxDelay: 100 * time.Millisecond,
		},
		{
			name:    "exponential backoff attempt 2",
			attempt: 2,
			config: RetryConfig{
				BaseDelay: 100 * time.Millisecond,
				Backoff:   BackoffExponential,
			},
			minDelay: 200 * time.Millisecond,
			maxDelay: 200 * time.Millisecond,
		},
		{
			name:    "linear backoff",
			attempt: 3,
			config: RetryConfig{
				BaseDelay: 100 * time.Millisecond,
				Backoff:   BackoffLinear,
			},
			minDelay: 300 * time.Millisecond,
			maxDelay: 300 * time.Millisecond,
		},
		{
			name:    "fixed backoff",
			attempt: 5,
			config: RetryConfig{
				BaseDelay: 100 * time.Millisecond,
				Backoff:   BackoffFixed,
			},
			minDelay: 100 * time.Millisecond,
			maxDelay: 100 * time.Millisecond,
		},
		{
			name:    "with max delay",
			attempt: 5,
			config: RetryConfig{
				BaseDelay: 100 * time.Millisecond,
				MaxDelay:  500 * time.Millisecond,
				Backoff:   BackoffExponential,
			},
			minDelay: 500 * time.Millisecond,
			maxDelay: 500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delay := executor.calculateBackoffDelay(tt.attempt, tt.config)

			if delay < tt.minDelay || delay > tt.maxDelay {
				t.Errorf("Expected delay between %v and %v, got %v", tt.minDelay, tt.maxDelay, delay)
			}
		})
	}
}

func TestCalculateBackoffDelayWithJitter(t *testing.T) {
	executor := &RetryableExecutor{}

	config := RetryConfig{
		BaseDelay:     100 * time.Millisecond,
		Backoff:       BackoffFixed,
		JitterPercent: 50, // 50% jitter
	}

	// Test multiple times to ensure jitter is working
	delays := make([]time.Duration, 10)
	for i := 0; i < 10; i++ {
		delays[i] = executor.calculateBackoffDelay(1, config)
	}

	// Check that we have some variation (not all delays are the same)
	allSame := true
	for i := 1; i < len(delays); i++ {
		if delays[i] != delays[0] {
			allSame = false
			break
		}
	}

	if allSame {
		t.Error("Expected jitter to create variation in delays")
	}

	// Check that all delays are within reasonable bounds (50-150ms with 50% jitter)
	for i, delay := range delays {
		if delay < 50*time.Millisecond || delay > 150*time.Millisecond {
			t.Errorf("Delay %d out of expected range: %v", i, delay)
		}
	}
}

func TestShouldRetry(t *testing.T) {
	executor := &RetryableExecutor{}

	policy := &Policy{
		FallbackOn: []ErrorType{ErrorTypeRateLimit, ErrorTypeTimeout},
	}

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "rate limited error",
			err:      types.NewAPIError(types.ErrRateLimited, "Rate limited"),
			expected: true,
		},
		{
			name:     "timeout error",
			err:      types.NewAPIError(types.ErrTimeout, "Timeout"),
			expected: true,
		},
		{
			name:     "auth failed error",
			err:      types.NewAPIError(types.ErrAuthFailed, "Auth failed"),
			expected: false,
		},
		{
			name:     "provider unavailable not in fallback list",
			err:      types.NewAPIError(types.ErrProviderUnavailable, "Unavailable"),
			expected: false,
		},
		{
			name:     "non-API error",
			err:      errors.New("generic error"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.shouldRetry(tt.err, policy)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestCircuitBreakerBasicFlow(t *testing.T) {
	cb := NewCircuitBreaker()
	provider := "test-provider"

	// Initially closed
	if !cb.CanExecute(provider) {
		t.Error("Expected circuit to be closed initially")
	}

	// Record failures to open circuit
	for i := 0; i < cb.failureThreshold; i++ {
		cb.RecordFailure(provider)
	}

	// Should be open now
	if cb.CanExecute(provider) {
		t.Error("Expected circuit to be open after failures")
	}

	if cb.GetState(provider) != CircuitOpen {
		t.Error("Expected circuit state to be open")
	}
}

func TestCircuitBreakerRecovery(t *testing.T) {
	cb := NewCircuitBreaker()
	cb.recoveryTimeout = 10 * time.Millisecond // Short timeout for testing
	provider := "test-provider"

	// Open the circuit
	for i := 0; i < cb.failureThreshold; i++ {
		cb.RecordFailure(provider)
	}

	// Should be open
	if cb.CanExecute(provider) {
		t.Error("Expected circuit to be open")
	}

	// Wait for recovery timeout
	time.Sleep(15 * time.Millisecond)

	// Should allow execution (half-open)
	if !cb.CanExecute(provider) {
		t.Error("Expected circuit to allow execution after recovery timeout")
	}

	// Record success to close circuit
	for i := 0; i < cb.halfOpenMaxCalls; i++ {
		cb.RecordSuccess(provider)
	}

	// Should be closed now
	if cb.GetState(provider) != CircuitClosed {
		t.Error("Expected circuit to be closed after successful calls")
	}
}

func TestCircuitBreakerHalfOpenFailure(t *testing.T) {
	cb := NewCircuitBreaker()
	cb.recoveryTimeout = 10 * time.Millisecond
	provider := "test-provider"

	// Open the circuit
	for i := 0; i < cb.failureThreshold; i++ {
		cb.RecordFailure(provider)
	}

	// Wait for recovery
	time.Sleep(15 * time.Millisecond)

	// Should be half-open
	if !cb.CanExecute(provider) {
		t.Error("Expected circuit to allow execution in half-open state")
	}

	// Record failure in half-open state
	cb.RecordFailure(provider)

	// Should be open again
	if cb.CanExecute(provider) {
		t.Error("Expected circuit to be open after failure in half-open state")
	}

	if cb.GetState(provider) != CircuitOpen {
		t.Error("Expected circuit state to be open after half-open failure")
	}
}

func TestFindFallbackProviders(t *testing.T) {
	router := NewRouter(nil)
	executor := NewRetryableExecutor(router, nil)

	// Add multiple providers
	provider1 := &mockProvider{
		name:         "provider1",
		models:       []string{"gpt-4"},
		capabilities: provider.Capabilities{Tools: true},
	}
	provider2 := &mockProvider{
		name:         "provider2",
		models:       []string{"gpt-4", "claude-3"},
		capabilities: provider.Capabilities{Tools: true},
	}
	provider3 := &mockProvider{
		name:         "provider3",
		models:       []string{"claude-3"},
		capabilities: provider.Capabilities{Tools: false}, // Different capabilities
	}

	router.AddProvider("provider1", provider1)
	router.AddProvider("provider2", provider2)
	router.AddProvider("provider3", provider3)

	policy := &Policy{
		Name:   "test-policy",
		Models: []string{"gpt-4", "claude-3"},
	}

	req := types.ChatRequest{
		Tools: []types.ToolDefinition{
			{Name: "test", Description: "test tool"},
		},
		Metadata: types.RequestMetadata{RequestID: "test-123"},
	}

	// Find fallbacks excluding provider1
	fallbacks := executor.findFallbackProviders(context.Background(), req, policy, "provider1")

	// Should find provider2 for gpt-4 (has tools)
	// Should NOT find provider3 for claude-3 (no tools support)
	foundProvider2 := false
	foundProvider3 := false

	for _, fb := range fallbacks {
		if fb.Provider == "provider2" {
			foundProvider2 = true
		}
		if fb.Provider == "provider3" {
			foundProvider3 = true
		}
	}

	if !foundProvider2 {
		t.Error("Expected to find provider2 as fallback")
	}

	if foundProvider3 {
		t.Error("Expected NOT to find provider3 as fallback (no tools support)")
	}
}
