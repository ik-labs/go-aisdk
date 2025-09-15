package router

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// Policy defines routing policies for provider selection
type Policy struct {
	Name         string      `yaml:"name" json:"name"`
	Models       []string    `yaml:"models" json:"models"`
	BudgetUSD    float64     `yaml:"budget_usd" json:"budget_usd"`
	MaxLatencyMS int         `yaml:"max_latency_ms" json:"max_latency_ms"`
	FallbackOn   []ErrorType `yaml:"fallback_on" json:"fallback_on"`
	RetryBudget  RetryConfig `yaml:"retry_budget" json:"retry_budget"`
	Priority     int         `yaml:"priority" json:"priority"` // Higher priority = preferred
}

// ErrorType represents types of errors that trigger fallbacks
type ErrorType string

const (
	ErrorTypeRateLimit   ErrorType = "rate_limit"
	ErrorTypeTimeout     ErrorType = "timeout"
	ErrorTypeUnavailable ErrorType = "unavailable"
	ErrorTypeValidation  ErrorType = "validation"
	ErrorTypeBudget      ErrorType = "budget"
	ErrorTypePolicy      ErrorType = "policy"
)

// RetryConfig defines retry behavior
type RetryConfig struct {
	MaxAttempts   int           `yaml:"max_attempts" json:"max_attempts"`
	BaseDelay     time.Duration `yaml:"base_delay" json:"base_delay"`
	MaxDelay      time.Duration `yaml:"max_delay" json:"max_delay"`
	JitterPercent float64       `yaml:"jitter_percent" json:"jitter_percent"`
	Backoff       BackoffType   `yaml:"backoff" json:"backoff"`
}

// BackoffType defines the backoff strategy
type BackoffType string

const (
	BackoffExponential BackoffType = "exponential"
	BackoffLinear      BackoffType = "linear"
	BackoffFixed       BackoffType = "fixed"
)

// RouteDecision represents a routing decision
type RouteDecision struct {
	RequestID    string                 `json:"request_id"`
	RouteID      string                 `json:"route_id"`
	Provider     string                 `json:"provider"`
	Model        string                 `json:"model"`
	Policy       string                 `json:"policy"`
	Reason       string                 `json:"reason"`
	Capabilities provider.Capabilities  `json:"capabilities"`
	Timestamp    time.Time              `json:"timestamp"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// Router handles provider selection and routing logic
type Router struct {
	policies  map[string]*Policy
	providers map[string]provider.Provider
	logger    *slog.Logger
	mutex     sync.RWMutex

	// Metrics and tracking
	decisions map[string]*RouteDecision
	costs     map[string]float64
	latencies map[string]time.Duration
}

// NewRouter creates a new router instance
func NewRouter(logger *slog.Logger) *Router {
	if logger == nil {
		logger = slog.Default()
	}

	return &Router{
		policies:  make(map[string]*Policy),
		providers: make(map[string]provider.Provider),
		logger:    logger,
		decisions: make(map[string]*RouteDecision),
		costs:     make(map[string]float64),
		latencies: make(map[string]time.Duration),
	}
}

// AddPolicy adds a routing policy
func (r *Router) AddPolicy(policy *Policy) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.policies[policy.Name] = policy
	r.logger.Info("Added routing policy",
		"policy", policy.Name,
		"models", policy.Models,
		"budget", policy.BudgetUSD,
		"max_latency", policy.MaxLatencyMS)
}

// AddProvider adds a provider to the router
func (r *Router) AddProvider(name string, p provider.Provider) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.providers[name] = p
	r.logger.Info("Added provider",
		"provider", name,
		"models", p.Models(),
		"capabilities", p.Capabilities())
}

// RouteRequest selects the best provider for a request
func (r *Router) RouteRequest(ctx context.Context, req types.ChatRequest) (*RouteDecision, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	requestID := req.Metadata.RequestID
	if requestID == "" {
		requestID = generateRequestID()
	}

	routeID := generateRouteID()

	// Find applicable policies
	applicablePolicies := r.findApplicablePolicies(req)
	if len(applicablePolicies) == 0 {
		return nil, types.NewAPIError(types.ErrPolicyViolation, "No applicable policies found for request")
	}

	// Evaluate each policy and find the best match
	var bestDecision *RouteDecision
	var bestScore float64

	for _, policy := range applicablePolicies {
		decision, score, err := r.evaluatePolicy(ctx, req, policy, requestID, routeID)
		if err != nil {
			r.logger.Warn("Policy evaluation failed",
				"policy", policy.Name,
				"error", err,
				"request_id", requestID)
			continue
		}

		if decision != nil && score > bestScore {
			bestDecision = decision
			bestScore = score
		}
	}

	if bestDecision == nil {
		return nil, types.NewAPIError(types.ErrProviderUnavailable, "No suitable provider found")
	}

	// Store the decision for tracking
	r.decisions[requestID] = bestDecision

	r.logger.Info("Route decision made",
		"request_id", requestID,
		"route_id", routeID,
		"provider", bestDecision.Provider,
		"model", bestDecision.Model,
		"policy", bestDecision.Policy,
		"reason", bestDecision.Reason,
		"score", bestScore)

	return bestDecision, nil
}

// findApplicablePolicies finds policies that can handle the request
func (r *Router) findApplicablePolicies(req types.ChatRequest) []*Policy {
	var applicable []*Policy

	for _, policy := range r.policies {
		if r.isPolicyApplicable(req, policy) {
			applicable = append(applicable, policy)
		}
	}

	return applicable
}

// isPolicyApplicable checks if a policy can handle the request
func (r *Router) isPolicyApplicable(req types.ChatRequest, policy *Policy) bool {
	// Check if any of the policy's models are available
	for _, modelName := range policy.Models {
		if r.isModelAvailable(modelName, req) {
			return true
		}
	}
	return false
}

// isModelAvailable checks if a model is available from any provider
func (r *Router) isModelAvailable(modelName string, req types.ChatRequest) bool {
	// Parse provider:model format (e.g., "openai:gpt-4o-mini")
	providerName, actualModel := r.parseModelName(modelName)

	for providerKey, p := range r.providers {
		// If a specific provider is requested, only check that provider
		if providerName != "" && providerKey != providerName {
			continue
		}

		for _, model := range p.Models() {
			if model == actualModel {
				// Check if provider capabilities match request requirements
				caps := p.Capabilities()
				if r.capabilitiesMatch(req, caps) {
					return true
				}
			}
		}
	}
	return false
}

// parseModelName parses "provider:model" format, returns ("", model) if no provider specified
func (r *Router) parseModelName(modelName string) (provider, model string) {
	parts := strings.SplitN(modelName, ":", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", modelName
}

// capabilitiesMatch checks if provider capabilities satisfy request requirements
func (r *Router) capabilitiesMatch(req types.ChatRequest, caps provider.Capabilities) bool {
	// Check if tools are required but not supported
	if len(req.Tools) > 0 && !caps.Tools {
		return false
	}

	// Check if JSON mode is required but not supported
	if req.JSONMode && !caps.JSONMode {
		return false
	}

	// Check token limits
	if req.MaxTokens > 0 && caps.MaxTokens > 0 && req.MaxTokens > caps.MaxTokens {
		return false
	}

	return true
}

// evaluatePolicy evaluates a policy for a request and returns a decision and score
func (r *Router) evaluatePolicy(_ context.Context, req types.ChatRequest, policy *Policy, requestID, routeID string) (*RouteDecision, float64, error) {
	var bestProvider provider.Provider
	var bestModel string
	var bestScore float64
	var bestReason string

	for _, modelName := range policy.Models {
		for providerName, p := range r.providers {
			// Check if provider supports this model
			if !r.providerSupportsModel(p, modelName) {
				continue
			}

			// Check capabilities
			caps := p.Capabilities()
			if !r.capabilitiesMatch(req, caps) {
				continue
			}

			// Calculate score for this provider/model combination
			score := r.calculateScore(p, modelName, policy, req)

			if score > bestScore {
				bestProvider = p
				bestModel = modelName
				bestScore = score
				bestReason = fmt.Sprintf("Best score %.2f for %s/%s", score, providerName, modelName)
			}
		}
	}

	if bestProvider == nil {
		return nil, 0, fmt.Errorf("no suitable provider found for policy %s", policy.Name)
	}

	decision := &RouteDecision{
		RequestID:    requestID,
		RouteID:      routeID,
		Provider:     bestProvider.Name(),
		Model:        bestModel,
		Policy:       policy.Name,
		Reason:       bestReason,
		Capabilities: bestProvider.Capabilities(),
		Timestamp:    time.Now(),
		Metadata:     make(map[string]interface{}),
	}

	return decision, bestScore, nil
}

// providerSupportsModel checks if a provider supports a specific model
func (r *Router) providerSupportsModel(p provider.Provider, modelName string) bool {
	// Parse provider:model format
	requestedProvider, actualModel := r.parseModelName(modelName)

	// If a specific provider is requested, check if this is the right provider
	if requestedProvider != "" && p.Name() != requestedProvider {
		return false
	}

	for _, model := range p.Models() {
		if model == actualModel {
			return true
		}
	}
	return false
}

// calculateScore calculates a score for a provider/model combination
func (r *Router) calculateScore(p provider.Provider, model string, policy *Policy, req types.ChatRequest) float64 {
	score := float64(policy.Priority) // Base score from policy priority

	// Factor in historical performance
	providerKey := fmt.Sprintf("%s/%s", p.Name(), model)

	// Latency factor (lower latency = higher score)
	if avgLatency, exists := r.latencies[providerKey]; exists {
		if policy.MaxLatencyMS > 0 {
			latencyScore := 1.0 - (float64(avgLatency.Milliseconds()) / float64(policy.MaxLatencyMS))
			if latencyScore > 0 {
				score += latencyScore * 10 // Weight latency heavily
			}
		}
	}

	// Cost factor (lower cost = higher score)
	if avgCost, exists := r.costs[providerKey]; exists {
		if policy.BudgetUSD > 0 {
			costScore := 1.0 - (avgCost / policy.BudgetUSD)
			if costScore > 0 {
				score += costScore * 5 // Weight cost moderately
			}
		}
	}

	// Capability bonus
	caps := p.Capabilities()
	if len(req.Tools) > 0 && caps.Tools {
		score += 2
	}
	if req.JSONMode && caps.JSONMode {
		score += 1
	}

	return score
}

// GetProvider returns a provider by name
func (r *Router) GetProvider(name string) (provider.Provider, bool) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	p, exists := r.providers[name]
	return p, exists
}

// GetDecision returns a routing decision by request ID
func (r *Router) GetDecision(requestID string) (*RouteDecision, bool) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	decision, exists := r.decisions[requestID]
	return decision, exists
}

// UpdateMetrics updates performance metrics for a provider/model
func (r *Router) UpdateMetrics(provider, model string, latency time.Duration, cost float64) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	key := fmt.Sprintf("%s/%s", provider, model)

	// Simple moving average for now - could be improved with exponential moving average
	if existing, exists := r.latencies[key]; exists {
		r.latencies[key] = (existing + latency) / 2
	} else {
		r.latencies[key] = latency
	}

	if existing, exists := r.costs[key]; exists {
		r.costs[key] = (existing + cost) / 2
	} else {
		r.costs[key] = cost
	}
}

// generateRequestID generates a unique request ID
func generateRequestID() string {
	return fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), rand.Intn(10000))
}

// generateRouteID generates a unique route ID
func generateRouteID() string {
	return fmt.Sprintf("route_%d_%d", time.Now().UnixNano(), rand.Intn(10000))
}
