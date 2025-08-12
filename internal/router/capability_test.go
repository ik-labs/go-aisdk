package router

import (
	"context"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewCapabilityManager(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	if cm == nil {
		t.Fatal("Expected capability manager to be created")
	}

	if cm.router != router {
		t.Error("Expected router to be set")
	}
}

func TestRouteWithDegradationNoNeed(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	// Add a provider that supports everything
	fullProvider := &mockProvider{
		name:   "full-provider",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools:     true,
			JSONMode:  true,
			MaxTokens: 8000,
		},
	}
	router.AddProvider("full-provider", fullProvider)

	// Add a policy
	policy := &Policy{
		Name:     "full-policy",
		Models:   []string{"gpt-4"},
		Priority: 1,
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
		Tools: []types.ToolDefinition{
			{Name: "test", Description: "test tool"},
		},
		JSONMode: true,
		Metadata: types.RequestMetadata{RequestID: "test-123"},
	}

	ctx := context.Background()
	decision, degradationEvent, err := cm.RouteWithDegradation(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if decision == nil {
		t.Fatal("Expected routing decision")
	}

	if degradationEvent != nil {
		t.Error("Expected no degradation event when provider supports all capabilities")
	}

	if decision.Provider != "full-provider" {
		t.Errorf("Expected provider full-provider, got %s", decision.Provider)
	}
}

func TestRouteWithDegradationToolsDisabled(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	var capturedEvent *CapabilityDegradationEvent
	cm.SetCapabilityDegradationHandler(func(event CapabilityDegradationEvent) {
		capturedEvent = &event
	})

	// Add a provider that doesn't support tools
	noToolsProvider := &mockProvider{
		name:   "no-tools",
		models: []string{"gpt-3.5-turbo"},
		capabilities: provider.Capabilities{
			Tools:     false,
			JSONMode:  true,
			MaxTokens: 4000,
		},
	}
	router.AddProvider("no-tools", noToolsProvider)

	// Add a policy
	policy := &Policy{
		Name:     "basic-policy",
		Models:   []string{"gpt-3.5-turbo"},
		Priority: 1,
	}
	router.AddPolicy(policy)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Use a tool"},
				},
			},
		},
		Tools: []types.ToolDefinition{
			{Name: "search", Description: "search tool"},
		},
		Metadata: types.RequestMetadata{RequestID: "degrade-123"},
	}

	ctx := context.Background()
	decision, degradationEvent, err := cm.RouteWithDegradation(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error with degradation, got %v", err)
	}

	if decision == nil {
		t.Fatal("Expected routing decision")
	}

	if degradationEvent == nil {
		t.Fatal("Expected degradation event")
	}

	if decision.Provider != "no-tools" {
		t.Errorf("Expected provider no-tools, got %s", decision.Provider)
	}

	// Check degradation event
	if len(degradationEvent.Degradations) != 1 {
		t.Errorf("Expected 1 degradation, got %d", len(degradationEvent.Degradations))
	}

	degradation := degradationEvent.Degradations[0]
	if degradation.Capability != "tools" {
		t.Errorf("Expected tools degradation, got %s", degradation.Capability)
	}

	if !degradation.From || degradation.To {
		t.Error("Expected tools to be degraded from true to false")
	}

	// Check that handler was called
	if capturedEvent == nil {
		t.Error("Expected degradation handler to be called")
	}
}

func TestRouteWithDegradationJSONModeDisabled(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	// Add a provider that doesn't support JSON mode
	noJSONProvider := &mockProvider{
		name:   "no-json",
		models: []string{"basic-model"},
		capabilities: provider.Capabilities{
			Tools:     false,
			JSONMode:  false,
			MaxTokens: 4000,
		},
	}
	router.AddProvider("no-json", noJSONProvider)

	// Add a policy
	policy := &Policy{
		Name:     "basic-policy",
		Models:   []string{"basic-model"},
		Priority: 1,
	}
	router.AddPolicy(policy)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Return JSON"},
				},
			},
		},
		JSONMode: true,
		Metadata: types.RequestMetadata{RequestID: "json-degrade-123"},
	}

	ctx := context.Background()
	_, degradationEvent, err := cm.RouteWithDegradation(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error with degradation, got %v", err)
	}

	if degradationEvent == nil {
		t.Fatal("Expected degradation event")
	}

	// Check degradation event
	found := false
	for _, degradation := range degradationEvent.Degradations {
		if degradation.Capability == "json_mode" {
			found = true
			if !degradation.From || degradation.To {
				t.Error("Expected JSON mode to be degraded from true to false")
			}
		}
	}

	if !found {
		t.Error("Expected JSON mode degradation")
	}
}

func TestRouteWithDegradationMaxTokensReduced(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	// Add a provider with limited max tokens
	limitedProvider := &mockProvider{
		name:   "limited",
		models: []string{"small-model"},
		capabilities: provider.Capabilities{
			Tools:     false,
			JSONMode:  false,
			MaxTokens: 2048,
		},
	}
	router.AddProvider("limited", limitedProvider)

	// Add a policy
	policy := &Policy{
		Name:     "limited-policy",
		Models:   []string{"small-model"},
		Priority: 1,
	}
	router.AddPolicy(policy)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Generate a long response"},
				},
			},
		},
		MaxTokens: 4000, // Request more than provider supports
		Metadata:  types.RequestMetadata{RequestID: "tokens-degrade-123"},
	}

	ctx := context.Background()
	_, degradationEvent, err := cm.RouteWithDegradation(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error with degradation, got %v", err)
	}

	if degradationEvent == nil {
		t.Fatal("Expected degradation event")
	}

	// Check degradation event
	found := false
	for _, degradation := range degradationEvent.Degradations {
		if degradation.Capability == "max_tokens" {
			found = true
			if degradation.Reason == "" {
				t.Error("Expected degradation reason to be set")
			}
		}
	}

	if !found {
		t.Error("Expected max_tokens degradation")
	}
}

func TestCheckPolicyViolationsBudgetExceeded(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	var capturedViolation *PolicyViolation
	cm.SetPolicyViolationHandler(func(violation PolicyViolation) {
		capturedViolation = &violation
	})

	policy := &Policy{
		Name:      "budget-policy",
		BudgetUSD: 0.01, // Very low budget
	}

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{RequestID: "budget-test-123"},
	}

	ctx := context.Background()
	err := cm.CheckPolicyViolations(ctx, req, policy, 0.05, 100*time.Millisecond) // Cost exceeds budget

	if err == nil {
		t.Fatal("Expected budget violation error")
	}

	if !types.IsErrorCode(err, types.ErrBudgetExceeded) {
		t.Errorf("Expected budget exceeded error, got %v", err)
	}

	// Check that handler was called
	if capturedViolation == nil {
		t.Fatal("Expected violation handler to be called")
	}

	if capturedViolation.ViolationType != "budget_exceeded" {
		t.Errorf("Expected budget_exceeded violation, got %s", capturedViolation.ViolationType)
	}

	if capturedViolation.PolicyName != "budget-policy" {
		t.Errorf("Expected policy name budget-policy, got %s", capturedViolation.PolicyName)
	}
}

func TestCheckPolicyViolationsLatencyExceeded(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	var capturedViolation *PolicyViolation
	cm.SetPolicyViolationHandler(func(violation PolicyViolation) {
		capturedViolation = &violation
	})

	policy := &Policy{
		Name:         "latency-policy",
		MaxLatencyMS: 100, // Very low latency limit
	}

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{RequestID: "latency-test-123"},
	}

	ctx := context.Background()
	err := cm.CheckPolicyViolations(ctx, req, policy, 0.001, 500*time.Millisecond) // Latency exceeds limit

	if err == nil {
		t.Fatal("Expected latency violation error")
	}

	if !types.IsErrorCode(err, types.ErrPolicyViolation) {
		t.Errorf("Expected policy violation error, got %v", err)
	}

	// Check that handler was called
	if capturedViolation == nil {
		t.Fatal("Expected violation handler to be called")
	}

	if capturedViolation.ViolationType != "latency_exceeded" {
		t.Errorf("Expected latency_exceeded violation, got %s", capturedViolation.ViolationType)
	}
}

func TestEstimateTokens(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	tests := []struct {
		name      string
		req       types.ChatRequest
		minTokens int
		maxTokens int
	}{
		{
			name: "simple message",
			req: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Hello world"},
						},
					},
				},
			},
			minTokens: 2,
			maxTokens: 10,
		},
		{
			name: "message with tools",
			req: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Use a tool"},
						},
					},
				},
				Tools: []types.ToolDefinition{
					{Name: "search", Description: "search tool"},
					{Name: "calc", Description: "calculator"},
				},
			},
			minTokens: 100, // Should include tool overhead
			maxTokens: 200,
		},
		{
			name: "long message",
			req: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "This is a very long message that should result in more tokens being estimated because it contains many words and characters that need to be tokenized by the language model."},
						},
					},
				},
			},
			minTokens: 30,
			maxTokens: 60,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := cm.estimateTokens(tt.req)

			if tokens < tt.minTokens || tokens > tt.maxTokens {
				t.Errorf("Expected tokens between %d and %d, got %d", tt.minTokens, tt.maxTokens, tokens)
			}
		})
	}
}

func TestEstimateCostAndLatency(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	mockProv := &mockProvider{
		name:   "test-provider",
		models: []string{"test-model"},
		capabilities: provider.Capabilities{
			Tools: true,
		},
	}

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello world"},
				},
			},
		},
	}

	cost, latency, err := cm.EstimateCostAndLatency(req, mockProv, "test-model")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if cost <= 0 {
		t.Errorf("Expected positive cost, got %f", cost)
	}

	if latency <= 0 {
		t.Errorf("Expected positive latency, got %v", latency)
	}
}

func TestValidateRequestAgainstPolicy(t *testing.T) {
	router := NewRouter(nil)
	cm := NewCapabilityManager(router, nil)

	// Add a provider
	mockProv := &mockProvider{
		name:   "test-provider",
		models: []string{"test-model"},
		capabilities: provider.Capabilities{
			Tools: true,
		},
	}
	router.AddProvider("test-provider", mockProv)

	// Policy with reasonable limits
	policy := &Policy{
		Name:         "reasonable-policy",
		Models:       []string{"test-model"},
		BudgetUSD:    1.0,
		MaxLatencyMS: 5000,
	}

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{RequestID: "validate-123"},
	}

	ctx := context.Background()
	err := cm.ValidateRequestAgainstPolicy(ctx, req, policy)

	if err != nil {
		t.Errorf("Expected no violation for reasonable request, got %v", err)
	}
}
