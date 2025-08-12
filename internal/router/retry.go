package router

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// RetryableExecutor handles retries and fallbacks for provider calls
type RetryableExecutor struct {
	router         *Router
	circuitBreaker *CircuitBreaker
	logger         *slog.Logger
}

// NewRetryableExecutor creates a new retryable executor
func NewRetryableExecutor(router *Router, logger *slog.Logger) *RetryableExecutor {
	if logger == nil {
		logger = slog.Default()
	}

	return &RetryableExecutor{
		router:         router,
		circuitBreaker: NewCircuitBreaker(),
		logger:         logger,
	}
}

// ExecuteWithRetry executes a request with retry and fallback logic
func (r *RetryableExecutor) ExecuteWithRetry(ctx context.Context, req types.ChatRequest, streaming bool) (interface{}, error) {
	decision, err := r.router.RouteRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	// Get the policy for retry configuration
	policy, exists := r.router.policies[decision.Policy]
	if !exists {
		return nil, types.NewAPIError(types.ErrPolicyViolation, "Policy not found")
	}

	// Try the primary route first
	result, err := r.executeWithProvider(ctx, req, decision, streaming)
	if err == nil {
		return result, nil
	}

	// Check if error is retryable
	if !r.shouldRetry(err, policy) {
		return nil, err
	}

	// Attempt retries with the same provider
	for attempt := 1; attempt < policy.RetryBudget.MaxAttempts; attempt++ {
		// Calculate backoff delay
		delay := r.calculateBackoffDelay(attempt, policy.RetryBudget)

		r.logger.Info("Retrying request",
			"request_id", decision.RequestID,
			"attempt", attempt+1,
			"delay", delay,
			"error", err.Error())

		// Wait for backoff delay
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}

		// Retry with the same provider
		result, err = r.executeWithProvider(ctx, req, decision, streaming)
		if err == nil {
			return result, nil
		}

		// If still failing, check if we should continue retrying
		if !r.shouldRetry(err, policy) {
			break
		}
	}

	// If retries failed, try fallback providers
	return r.executeWithFallback(ctx, req, decision, policy, streaming, err)
}

// executeWithProvider executes a request with a specific provider
func (r *RetryableExecutor) executeWithProvider(ctx context.Context, req types.ChatRequest, decision *RouteDecision, streaming bool) (interface{}, error) {
	provider, exists := r.router.GetProvider(decision.Provider)
	if !exists {
		return nil, types.NewAPIError(types.ErrProviderUnavailable, fmt.Sprintf("Provider %s not found", decision.Provider))
	}

	// Check circuit breaker
	if !r.circuitBreaker.CanExecute(decision.Provider) {
		return nil, types.NewAPIError(types.ErrProviderUnavailable, fmt.Sprintf("Circuit breaker open for provider %s", decision.Provider))
	}

	// Set the model in the request
	req.Model = decision.Model

	start := time.Now()
	var result interface{}
	var err error

	if streaming {
		result, err = provider.Stream(ctx, req)
	} else {
		result, err = provider.Chat(ctx, req)
	}

	duration := time.Since(start)

	// Update circuit breaker and metrics
	if err != nil {
		r.circuitBreaker.RecordFailure(decision.Provider)
		r.logger.Error("Provider call failed",
			"provider", decision.Provider,
			"model", decision.Model,
			"duration", duration,
			"error", err)
	} else {
		r.circuitBreaker.RecordSuccess(decision.Provider)

		// Estimate cost for metrics (would be more accurate with actual usage)
		estimatedUsage := types.TokenUsage{
			PromptTokens:     100, // Rough estimate
			CompletionTokens: 50,  // Rough estimate
			Model:            decision.Model,
			Provider:         decision.Provider,
		}
		costEstimate := provider.Cost(estimatedUsage)

		r.router.UpdateMetrics(decision.Provider, decision.Model, duration, costEstimate.TotalCost)

		r.logger.Info("Provider call succeeded",
			"provider", decision.Provider,
			"model", decision.Model,
			"duration", duration,
			"cost", costEstimate.TotalCost)
	}

	return result, err
}

// executeWithFallback tries fallback providers when primary fails
func (r *RetryableExecutor) executeWithFallback(ctx context.Context, req types.ChatRequest, originalDecision *RouteDecision, policy *Policy, streaming bool, originalErr error) (interface{}, error) {
	r.logger.Info("Attempting fallback",
		"request_id", originalDecision.RequestID,
		"original_provider", originalDecision.Provider,
		"original_error", originalErr.Error())

	// Find alternative providers for the same policy
	fallbackDecisions := r.findFallbackProviders(ctx, req, policy, originalDecision.Provider)

	for _, decision := range fallbackDecisions {
		r.logger.Info("Trying fallback provider",
			"request_id", originalDecision.RequestID,
			"fallback_provider", decision.Provider,
			"fallback_model", decision.Model)

		result, err := r.executeWithProvider(ctx, req, decision, streaming)
		if err == nil {
			r.logger.Info("Fallback succeeded",
				"request_id", originalDecision.RequestID,
				"fallback_provider", decision.Provider)
			return result, nil
		}

		r.logger.Warn("Fallback failed",
			"request_id", originalDecision.RequestID,
			"fallback_provider", decision.Provider,
			"error", err.Error())
	}

	// All fallbacks failed, return the original error
	return nil, originalErr
}

// findFallbackProviders finds alternative providers for fallback
func (r *RetryableExecutor) findFallbackProviders(ctx context.Context, req types.ChatRequest, policy *Policy, excludeProvider string) []*RouteDecision {
	var fallbacks []*RouteDecision

	for _, modelName := range policy.Models {
		for providerName, p := range r.router.providers {
			// Skip the failed provider
			if providerName == excludeProvider {
				continue
			}

			// Check if provider supports this model
			if !r.router.providerSupportsModel(p, modelName) {
				continue
			}

			// Check capabilities
			caps := p.Capabilities()
			if !r.router.capabilitiesMatch(req, caps) {
				continue
			}

			// Create fallback decision
			decision := &RouteDecision{
				RequestID:    req.Metadata.RequestID,
				RouteID:      generateRouteID(),
				Provider:     providerName,
				Model:        modelName,
				Policy:       policy.Name,
				Reason:       fmt.Sprintf("Fallback from %s", excludeProvider),
				Capabilities: caps,
				Timestamp:    time.Now(),
			}

			fallbacks = append(fallbacks, decision)
		}
	}

	return fallbacks
}

// shouldRetry determines if an error should trigger a retry
func (r *RetryableExecutor) shouldRetry(err error, policy *Policy) bool {
	if !types.IsErrorCode(err, types.ErrRateLimited) &&
		!types.IsErrorCode(err, types.ErrProviderUnavailable) &&
		!types.IsErrorCode(err, types.ErrTimeout) &&
		!types.IsErrorCode(err, types.ErrValidationFailed) &&
		!types.IsErrorCode(err, types.ErrBudgetExceeded) &&
		!types.IsErrorCode(err, types.ErrPolicyViolation) {
		return false
	}

	// Check if this error type is configured for fallback
	if types.IsErrorCode(err, types.ErrRateLimited) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypeRateLimit)
	}
	if types.IsErrorCode(err, types.ErrProviderUnavailable) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypeUnavailable)
	}
	if types.IsErrorCode(err, types.ErrTimeout) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypeTimeout)
	}
	if types.IsErrorCode(err, types.ErrValidationFailed) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypeValidation)
	}
	if types.IsErrorCode(err, types.ErrBudgetExceeded) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypeBudget)
	}
	if types.IsErrorCode(err, types.ErrPolicyViolation) {
		return r.containsErrorType(policy.FallbackOn, ErrorTypePolicy)
	}

	return false
}

// containsErrorType checks if an error type is in the fallback list
func (r *RetryableExecutor) containsErrorType(fallbackOn []ErrorType, errorType ErrorType) bool {
	for _, et := range fallbackOn {
		if et == errorType {
			return true
		}
	}
	return false
}

// calculateBackoffDelay calculates the delay for a retry attempt
func (r *RetryableExecutor) calculateBackoffDelay(attempt int, config RetryConfig) time.Duration {
	var delay time.Duration

	switch config.Backoff {
	case BackoffExponential:
		delay = time.Duration(float64(config.BaseDelay) * math.Pow(2, float64(attempt-1)))
	case BackoffLinear:
		delay = time.Duration(int64(config.BaseDelay) * int64(attempt))
	case BackoffFixed:
		delay = config.BaseDelay
	default:
		delay = config.BaseDelay
	}

	// Apply max delay limit
	if config.MaxDelay > 0 && delay > config.MaxDelay {
		delay = config.MaxDelay
	}

	// Apply jitter
	if config.JitterPercent > 0 {
		jitter := float64(delay) * config.JitterPercent / 100.0
		jitterAmount := time.Duration(rand.Float64() * jitter)
		if rand.Float64() < 0.5 {
			delay -= jitterAmount
		} else {
			delay += jitterAmount
		}
	}

	// Ensure minimum delay
	if delay < 0 {
		delay = config.BaseDelay
	}

	return delay
}

// CircuitBreaker implements the circuit breaker pattern for provider health
type CircuitBreaker struct {
	providers map[string]*ProviderState
	mutex     sync.RWMutex

	// Configuration
	failureThreshold int
	recoveryTimeout  time.Duration
	halfOpenMaxCalls int
}

// ProviderState tracks the state of a provider in the circuit breaker
type ProviderState struct {
	failures      int
	lastFailure   time.Time
	state         CircuitState
	halfOpenCalls int
}

// CircuitState represents the state of a circuit breaker
type CircuitState int

const (
	CircuitClosed CircuitState = iota
	CircuitOpen
	CircuitHalfOpen
)

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker() *CircuitBreaker {
	return &CircuitBreaker{
		providers:        make(map[string]*ProviderState),
		failureThreshold: 5,                // Open after 5 failures
		recoveryTimeout:  30 * time.Second, // Try recovery after 30 seconds
		halfOpenMaxCalls: 3,                // Allow 3 calls in half-open state
	}
}

// CanExecute checks if a provider can be called
func (cb *CircuitBreaker) CanExecute(provider string) bool {
	cb.mutex.RLock()
	defer cb.mutex.RUnlock()

	state, exists := cb.providers[provider]
	if !exists {
		return true // New provider, allow execution
	}

	switch state.state {
	case CircuitClosed:
		return true
	case CircuitOpen:
		// Check if recovery timeout has passed
		if time.Since(state.lastFailure) > cb.recoveryTimeout {
			// Transition to half-open
			cb.mutex.RUnlock()
			cb.mutex.Lock()
			state.state = CircuitHalfOpen
			state.halfOpenCalls = 0
			cb.mutex.Unlock()
			cb.mutex.RLock()
			return true
		}
		return false
	case CircuitHalfOpen:
		return state.halfOpenCalls < cb.halfOpenMaxCalls
	default:
		return false
	}
}

// RecordSuccess records a successful call
func (cb *CircuitBreaker) RecordSuccess(provider string) {
	cb.mutex.Lock()
	defer cb.mutex.Unlock()

	state, exists := cb.providers[provider]
	if !exists {
		state = &ProviderState{state: CircuitClosed}
		cb.providers[provider] = state
	}

	switch state.state {
	case CircuitClosed:
		// Reset failure count on success
		state.failures = 0
	case CircuitHalfOpen:
		state.halfOpenCalls++
		// If we've had enough successful calls, close the circuit
		if state.halfOpenCalls >= cb.halfOpenMaxCalls {
			state.state = CircuitClosed
			state.failures = 0
		}
	}
}

// RecordFailure records a failed call
func (cb *CircuitBreaker) RecordFailure(provider string) {
	cb.mutex.Lock()
	defer cb.mutex.Unlock()

	state, exists := cb.providers[provider]
	if !exists {
		state = &ProviderState{state: CircuitClosed}
		cb.providers[provider] = state
	}

	state.failures++
	state.lastFailure = time.Now()

	switch state.state {
	case CircuitClosed:
		if state.failures >= cb.failureThreshold {
			state.state = CircuitOpen
		}
	case CircuitHalfOpen:
		// Any failure in half-open state opens the circuit
		state.state = CircuitOpen
		state.halfOpenCalls = 0
	}
}

// GetState returns the current state of a provider's circuit
func (cb *CircuitBreaker) GetState(provider string) CircuitState {
	cb.mutex.RLock()
	defer cb.mutex.RUnlock()

	state, exists := cb.providers[provider]
	if !exists {
		return CircuitClosed
	}

	return state.state
}
