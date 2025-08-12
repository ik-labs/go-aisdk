package router

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// CapabilityDegradationEvent represents a capability downgrade event
type CapabilityDegradationEvent struct {
	RequestID    string                  `json:"request_id"`
	RouteID      string                  `json:"route_id"`
	Provider     string                  `json:"provider"`
	Model        string                  `json:"model"`
	Reason       string                  `json:"reason"`
	Degradations []CapabilityDegradation `json:"degradations"`
	Timestamp    time.Time               `json:"timestamp"`
	OriginalCaps provider.Capabilities   `json:"original_capabilities"`
	DegradedCaps provider.Capabilities   `json:"degraded_capabilities"`
}

// CapabilityDegradation represents a specific capability that was degraded
type CapabilityDegradation struct {
	Capability string `json:"capability"`
	From       bool   `json:"from"`
	To         bool   `json:"to"`
	Reason     string `json:"reason"`
}

// PolicyViolation represents a policy violation
type PolicyViolation struct {
	RequestID     string                 `json:"request_id"`
	PolicyName    string                 `json:"policy_name"`
	ViolationType string                 `json:"violation_type"`
	Details       map[string]interface{} `json:"details"`
	Timestamp     time.Time              `json:"timestamp"`
}

// CapabilityManager handles capability degradation and policy enforcement
type CapabilityManager struct {
	router *Router
	logger *slog.Logger

	// Event handlers
	onCapabilityDegradation func(CapabilityDegradationEvent)
	onPolicyViolation       func(PolicyViolation)
}

// NewCapabilityManager creates a new capability manager
func NewCapabilityManager(router *Router, logger *slog.Logger) *CapabilityManager {
	if logger == nil {
		logger = slog.Default()
	}

	return &CapabilityManager{
		router: router,
		logger: logger,
	}
}

// SetCapabilityDegradationHandler sets the handler for capability degradation events
func (cm *CapabilityManager) SetCapabilityDegradationHandler(handler func(CapabilityDegradationEvent)) {
	cm.onCapabilityDegradation = handler
}

// SetPolicyViolationHandler sets the handler for policy violation events
func (cm *CapabilityManager) SetPolicyViolationHandler(handler func(PolicyViolation)) {
	cm.onPolicyViolation = handler
}

// RouteWithDegradation routes a request with automatic capability degradation
func (cm *CapabilityManager) RouteWithDegradation(ctx context.Context, req types.ChatRequest) (*RouteDecision, *CapabilityDegradationEvent, error) {
	// First, try normal routing
	decision, err := cm.router.RouteRequest(ctx, req)
	if err == nil {
		// No degradation needed
		return decision, nil, nil
	}

	// If routing failed, try with capability degradation
	if types.IsErrorCode(err, types.ErrProviderUnavailable) || types.IsErrorCode(err, types.ErrPolicyViolation) {
		return cm.routeWithCapabilityDegradation(ctx, req)
	}

	return nil, nil, err
}

// routeWithCapabilityDegradation attempts routing with degraded capabilities
func (cm *CapabilityManager) routeWithCapabilityDegradation(ctx context.Context, req types.ChatRequest) (*RouteDecision, *CapabilityDegradationEvent, error) {
	originalReq := req
	degradations := []CapabilityDegradation{}

	// Try degrading tools first
	if len(req.Tools) > 0 {
		cm.logger.Info("Attempting capability degradation: disabling tools",
			"request_id", req.Metadata.RequestID,
			"original_tools", len(req.Tools))

		degradedReq := req
		degradedReq.Tools = nil

		decision, err := cm.router.RouteRequest(ctx, degradedReq)
		if err == nil {
			// Success with degraded capabilities
			degradation := CapabilityDegradation{
				Capability: "tools",
				From:       true,
				To:         false,
				Reason:     "No providers available with tool support",
			}
			degradations = append(degradations, degradation)

			event := cm.createDegradationEvent(decision, originalReq, degradedReq, degradations, "Tools disabled due to provider limitations")

			cm.logger.Warn("Capability degradation applied",
				"request_id", decision.RequestID,
				"route_id", decision.RouteID,
				"provider", decision.Provider,
				"degradation", "tools_disabled")

			if cm.onCapabilityDegradation != nil {
				cm.onCapabilityDegradation(event)
			}

			return decision, &event, nil
		}

		req = degradedReq // Continue with tools disabled for further degradation attempts
	}

	// Try degrading JSON mode
	if req.JSONMode {
		cm.logger.Info("Attempting capability degradation: disabling JSON mode",
			"request_id", req.Metadata.RequestID)

		degradedReq := req
		degradedReq.JSONMode = false
		degradedReq.ResponseFormat = nil

		decision, err := cm.router.RouteRequest(ctx, degradedReq)
		if err == nil {
			// Success with degraded capabilities
			degradation := CapabilityDegradation{
				Capability: "json_mode",
				From:       true,
				To:         false,
				Reason:     "No providers available with JSON mode support",
			}
			degradations = append(degradations, degradation)

			event := cm.createDegradationEvent(decision, originalReq, degradedReq, degradations, "JSON mode disabled due to provider limitations")

			cm.logger.Warn("Capability degradation applied",
				"request_id", decision.RequestID,
				"route_id", decision.RouteID,
				"provider", decision.Provider,
				"degradation", "json_mode_disabled")

			if cm.onCapabilityDegradation != nil {
				cm.onCapabilityDegradation(event)
			}

			return decision, &event, nil
		}

		req = degradedReq // Continue with JSON mode disabled
	}

	// Try reducing max tokens
	if req.MaxTokens > 2048 {
		cm.logger.Info("Attempting capability degradation: reducing max tokens",
			"request_id", req.Metadata.RequestID,
			"original_max_tokens", req.MaxTokens,
			"reduced_max_tokens", 2048)

		degradedReq := req
		degradedReq.MaxTokens = 2048

		decision, err := cm.router.RouteRequest(ctx, degradedReq)
		if err == nil {
			// Success with degraded capabilities
			degradation := CapabilityDegradation{
				Capability: "max_tokens",
				From:       true,
				To:         true,
				Reason:     fmt.Sprintf("Reduced max tokens from %d to %d", originalReq.MaxTokens, 2048),
			}
			degradations = append(degradations, degradation)

			event := cm.createDegradationEvent(decision, originalReq, degradedReq, degradations, "Max tokens reduced due to provider limitations")

			cm.logger.Warn("Capability degradation applied",
				"request_id", decision.RequestID,
				"route_id", decision.RouteID,
				"provider", decision.Provider,
				"degradation", "max_tokens_reduced")

			if cm.onCapabilityDegradation != nil {
				cm.onCapabilityDegradation(event)
			}

			return decision, &event, nil
		}
	}

	// All degradation attempts failed
	return nil, nil, types.NewAPIError(types.ErrProviderUnavailable, "No suitable provider found even with capability degradation")
}

// createDegradationEvent creates a capability degradation event
func (cm *CapabilityManager) createDegradationEvent(decision *RouteDecision, originalReq, degradedReq types.ChatRequest, degradations []CapabilityDegradation, reason string) CapabilityDegradationEvent {
	originalCaps := provider.Capabilities{
		Tools:     len(originalReq.Tools) > 0,
		JSONMode:  originalReq.JSONMode,
		MaxTokens: originalReq.MaxTokens,
	}

	degradedCaps := provider.Capabilities{
		Tools:     len(degradedReq.Tools) > 0,
		JSONMode:  degradedReq.JSONMode,
		MaxTokens: degradedReq.MaxTokens,
	}

	return CapabilityDegradationEvent{
		RequestID:    decision.RequestID,
		RouteID:      decision.RouteID,
		Provider:     decision.Provider,
		Model:        decision.Model,
		Reason:       reason,
		Degradations: degradations,
		Timestamp:    time.Now(),
		OriginalCaps: originalCaps,
		DegradedCaps: degradedCaps,
	}
}

// CheckPolicyViolations checks for policy violations and emits events
func (cm *CapabilityManager) CheckPolicyViolations(ctx context.Context, req types.ChatRequest, policy *Policy, estimatedCost float64, estimatedLatency time.Duration) error {
	violations := []PolicyViolation{}

	// Check budget violations
	if policy.BudgetUSD > 0 && estimatedCost > policy.BudgetUSD {
		violation := PolicyViolation{
			RequestID:     req.Metadata.RequestID,
			PolicyName:    policy.Name,
			ViolationType: "budget_exceeded",
			Details: map[string]interface{}{
				"estimated_cost": estimatedCost,
				"budget_limit":   policy.BudgetUSD,
				"overage":        estimatedCost - policy.BudgetUSD,
			},
			Timestamp: time.Now(),
		}
		violations = append(violations, violation)

		cm.logger.Error("Policy violation: budget exceeded",
			"request_id", req.Metadata.RequestID,
			"policy", policy.Name,
			"estimated_cost", estimatedCost,
			"budget_limit", policy.BudgetUSD)

		if cm.onPolicyViolation != nil {
			cm.onPolicyViolation(violation)
		}
	}

	// Check latency violations
	if policy.MaxLatencyMS > 0 && estimatedLatency > time.Duration(policy.MaxLatencyMS)*time.Millisecond {
		violation := PolicyViolation{
			RequestID:     req.Metadata.RequestID,
			PolicyName:    policy.Name,
			ViolationType: "latency_exceeded",
			Details: map[string]interface{}{
				"estimated_latency_ms": estimatedLatency.Milliseconds(),
				"latency_limit_ms":     policy.MaxLatencyMS,
				"overage_ms":           estimatedLatency.Milliseconds() - int64(policy.MaxLatencyMS),
			},
			Timestamp: time.Now(),
		}
		violations = append(violations, violation)

		cm.logger.Error("Policy violation: latency exceeded",
			"request_id", req.Metadata.RequestID,
			"policy", policy.Name,
			"estimated_latency", estimatedLatency,
			"latency_limit", policy.MaxLatencyMS)

		if cm.onPolicyViolation != nil {
			cm.onPolicyViolation(violation)
		}
	}

	// Return error if there are violations
	if len(violations) > 0 {
		violationType := violations[0].ViolationType
		if violationType == "budget_exceeded" {
			return types.NewAPIError(types.ErrBudgetExceeded, fmt.Sprintf("Request exceeds budget limit: $%.4f > $%.4f", estimatedCost, policy.BudgetUSD))
		} else if violationType == "latency_exceeded" {
			return types.NewAPIError(types.ErrPolicyViolation, fmt.Sprintf("Request exceeds latency limit: %dms > %dms", estimatedLatency.Milliseconds(), policy.MaxLatencyMS))
		}
		return types.NewAPIError(types.ErrPolicyViolation, "Policy violation detected")
	}

	return nil
}

// EstimateCostAndLatency estimates the cost and latency for a request
func (cm *CapabilityManager) EstimateCostAndLatency(req types.ChatRequest, provider provider.Provider, model string) (float64, time.Duration, error) {
	// Rough estimation based on message content
	totalTokens := cm.estimateTokens(req)

	usage := types.TokenUsage{
		PromptTokens:     int(float64(totalTokens) * 0.7), // Rough split
		CompletionTokens: int(float64(totalTokens) * 0.3),
		Model:            model,
		Provider:         provider.Name(),
	}

	costEstimate := provider.Cost(usage)

	// Estimate latency based on historical data or defaults
	providerKey := fmt.Sprintf("%s/%s", provider.Name(), model)
	latency := time.Duration(500) * time.Millisecond // Default estimate

	if historicalLatency, exists := cm.router.latencies[providerKey]; exists {
		latency = historicalLatency
	}

	return costEstimate.TotalCost, latency, nil
}

// estimateTokens provides a rough token count estimate
func (cm *CapabilityManager) estimateTokens(req types.ChatRequest) int {
	totalChars := 0

	for _, msg := range req.Messages {
		for _, content := range msg.Content {
			if content.Type == types.ContentTypeText {
				if text, ok := content.Data.(string); ok {
					totalChars += len(text)
				}
			}
		}
	}

	// Rough approximation: 4 characters per token
	estimatedTokens := totalChars / 4

	// Add overhead for tools, system messages, etc.
	if len(req.Tools) > 0 {
		estimatedTokens += len(req.Tools) * 50 // Rough tool schema overhead
	}

	// Minimum token count
	if estimatedTokens < 10 {
		estimatedTokens = 10
	}

	return estimatedTokens
}

// ValidateRequestAgainstPolicy validates a request against a policy before routing
func (cm *CapabilityManager) ValidateRequestAgainstPolicy(ctx context.Context, req types.ChatRequest, policy *Policy) error {
	// Find a provider that could handle this request to get cost/latency estimates
	for _, modelName := range policy.Models {
		for _, p := range cm.router.providers {
			if cm.router.providerSupportsModel(p, modelName) && cm.router.capabilitiesMatch(req, p.Capabilities()) {
				cost, latency, err := cm.EstimateCostAndLatency(req, p, modelName)
				if err != nil {
					continue
				}

				return cm.CheckPolicyViolations(ctx, req, policy, cost, latency)
			}
		}
	}

	return types.NewAPIError(types.ErrPolicyViolation, "No suitable provider found for policy validation")
}
