package router

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/types"
)

// mockProvider implements the provider.Provider interface for testing
type mockProvider struct {
	name         string
	models       []string
	capabilities provider.Capabilities
}

func (m *mockProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	return &types.ChatResponse{}, nil
}

func (m *mockProvider) Stream(ctx context.Context, req types.ChatRequest) (provider.Stream, error) {
	return nil, nil
}

func (m *mockProvider) Capabilities() provider.Capabilities {
	return m.capabilities
}

func (m *mockProvider) Cost(usage types.TokenUsage) types.CostEstimate {
	return types.CostEstimate{
		TotalCost: 0.001,
		Currency:  "USD",
	}
}

func (m *mockProvider) Name() string {
	return m.name
}

func (m *mockProvider) Models() []string {
	return m.models
}

func TestNewRouter(t *testing.T) {
	logger := slog.Default()
	router := NewRouter(logger)

	if router == nil {
		t.Fatal("Expected router to be created")
	}

	if router.logger != logger {
		t.Error("Expected logger to be set")
	}

	if router.policies == nil {
		t.Error("Expected policies map to be initialized")
	}

	if router.providers == nil {
		t.Error("Expected providers map to be initialized")
	}
}

func TestAddPolicy(t *testing.T) {
	router := NewRouter(nil)

	policy := &Policy{
		Name:         "test-policy",
		Models:       []string{"gpt-4", "claude-3"},
		BudgetUSD:    10.0,
		MaxLatencyMS: 5000,
		Priority:     1,
	}

	router.AddPolicy(policy)

	if len(router.policies) != 1 {
		t.Errorf("Expected 1 policy, got %d", len(router.policies))
	}

	stored := router.policies["test-policy"]
	if stored == nil {
		t.Fatal("Expected policy to be stored")
	}

	if stored.Name != policy.Name {
		t.Errorf("Expected policy name %s, got %s", policy.Name, stored.Name)
	}
}

func TestAddProvider(t *testing.T) {
	router := NewRouter(nil)

	mockProv := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4", "gpt-3.5-turbo"},
		capabilities: provider.Capabilities{
			Tools:     true,
			JSONMode:  true,
			MaxTokens: 4096,
		},
	}

	router.AddProvider("openai", mockProv)

	if len(router.providers) != 1 {
		t.Errorf("Expected 1 provider, got %d", len(router.providers))
	}

	stored, exists := router.GetProvider("openai")
	if !exists {
		t.Fatal("Expected provider to be stored")
	}

	if stored.Name() != "openai" {
		t.Errorf("Expected provider name openai, got %s", stored.Name())
	}
}

func TestRouteRequest(t *testing.T) {
	router := NewRouter(nil)

	// Add a mock provider
	mockProv := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4", "gpt-3.5-turbo"},
		capabilities: provider.Capabilities{
			Tools:     true,
			JSONMode:  true,
			MaxTokens: 4096,
		},
	}
	router.AddProvider("openai", mockProv)

	// Add a policy
	policy := &Policy{
		Name:         "default",
		Models:       []string{"gpt-4"},
		BudgetUSD:    10.0,
		MaxLatencyMS: 5000,
		Priority:     1,
	}
	router.AddPolicy(policy)

	// Create a test request
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model: "gpt-4",
		Metadata: types.RequestMetadata{
			RequestID: "test-req-123",
		},
	}

	ctx := context.Background()
	decision, err := router.RouteRequest(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if decision == nil {
		t.Fatal("Expected routing decision")
	}

	if decision.Provider != "openai" {
		t.Errorf("Expected provider openai, got %s", decision.Provider)
	}

	if decision.Model != "gpt-4" {
		t.Errorf("Expected model gpt-4, got %s", decision.Model)
	}

	if decision.Policy != "default" {
		t.Errorf("Expected policy default, got %s", decision.Policy)
	}

	if decision.RequestID != "test-req-123" {
		t.Errorf("Expected request ID test-req-123, got %s", decision.RequestID)
	}
}

func TestRouteRequestWithTools(t *testing.T) {
	router := NewRouter(nil)

	// Add a provider that supports tools
	toolProvider := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools:     true,
			JSONMode:  true,
			MaxTokens: 4096,
		},
	}
	router.AddProvider("openai", toolProvider)

	// Add a provider that doesn't support tools
	noToolProvider := &mockProvider{
		name:   "basic",
		models: []string{"gpt-3.5-turbo"},
		capabilities: provider.Capabilities{
			Tools:     false,
			JSONMode:  false,
			MaxTokens: 2048,
		},
	}
	router.AddProvider("basic", noToolProvider)

	// Add policies for both
	policy := &Policy{
		Name:     "tool-policy",
		Models:   []string{"gpt-4", "gpt-3.5-turbo"},
		Priority: 1,
	}
	router.AddPolicy(policy)

	// Create a request with tools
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
			{
				Name:        "search",
				Description: "Search the web",
				Schema:      map[string]interface{}{"type": "object"},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "tool-req-123",
		},
	}

	ctx := context.Background()
	decision, err := router.RouteRequest(ctx, req)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Should route to the provider that supports tools
	if decision.Provider != "openai" {
		t.Errorf("Expected provider openai (supports tools), got %s", decision.Provider)
	}

	if decision.Model != "gpt-4" {
		t.Errorf("Expected model gpt-4, got %s", decision.Model)
	}
}

func TestRouteRequestNoApplicablePolicy(t *testing.T) {
	router := NewRouter(nil)

	// Add a provider but no policies
	mockProv := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools: true,
		},
	}
	router.AddProvider("openai", mockProv)

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
	}

	ctx := context.Background()
	_, err := router.RouteRequest(ctx, req)

	if err == nil {
		t.Fatal("Expected error for no applicable policies")
	}

	if !types.IsErrorCode(err, types.ErrPolicyViolation) {
		t.Errorf("Expected policy violation error, got %v", err)
	}
}

func TestCapabilitiesMatch(t *testing.T) {
	router := NewRouter(nil)

	tests := []struct {
		name         string
		req          types.ChatRequest
		capabilities provider.Capabilities
		expected     bool
	}{
		{
			name: "tools required but not supported",
			req: types.ChatRequest{
				Tools: []types.ToolDefinition{
					{Name: "test", Description: "test tool"},
				},
			},
			capabilities: provider.Capabilities{Tools: false},
			expected:     false,
		},
		{
			name: "tools required and supported",
			req: types.ChatRequest{
				Tools: []types.ToolDefinition{
					{Name: "test", Description: "test tool"},
				},
			},
			capabilities: provider.Capabilities{Tools: true},
			expected:     true,
		},
		{
			name:         "json mode required but not supported",
			req:          types.ChatRequest{JSONMode: true},
			capabilities: provider.Capabilities{JSONMode: false},
			expected:     false,
		},
		{
			name:         "json mode required and supported",
			req:          types.ChatRequest{JSONMode: true},
			capabilities: provider.Capabilities{JSONMode: true},
			expected:     true,
		},
		{
			name:         "max tokens exceeded",
			req:          types.ChatRequest{MaxTokens: 8000},
			capabilities: provider.Capabilities{MaxTokens: 4000},
			expected:     false,
		},
		{
			name:         "max tokens within limit",
			req:          types.ChatRequest{MaxTokens: 2000},
			capabilities: provider.Capabilities{MaxTokens: 4000},
			expected:     true,
		},
		{
			name:         "no requirements",
			req:          types.ChatRequest{},
			capabilities: provider.Capabilities{},
			expected:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := router.capabilitiesMatch(tt.req, tt.capabilities)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestUpdateMetrics(t *testing.T) {
	router := NewRouter(nil)

	provider := "openai"
	model := "gpt-4"
	latency := 500 * time.Millisecond
	cost := 0.002

	// Update metrics
	router.UpdateMetrics(provider, model, latency, cost)

	key := "openai/gpt-4"

	if storedLatency, exists := router.latencies[key]; !exists {
		t.Error("Expected latency to be stored")
	} else if storedLatency != latency {
		t.Errorf("Expected latency %v, got %v", latency, storedLatency)
	}

	if storedCost, exists := router.costs[key]; !exists {
		t.Error("Expected cost to be stored")
	} else if storedCost != cost {
		t.Errorf("Expected cost %f, got %f", cost, storedCost)
	}

	// Update again to test averaging
	newLatency := 300 * time.Millisecond
	newCost := 0.001

	router.UpdateMetrics(provider, model, newLatency, newCost)

	expectedAvgLatency := (latency + newLatency) / 2
	expectedAvgCost := (cost + newCost) / 2

	if storedLatency := router.latencies[key]; storedLatency != expectedAvgLatency {
		t.Errorf("Expected average latency %v, got %v", expectedAvgLatency, storedLatency)
	}

	if storedCost := router.costs[key]; storedCost != expectedAvgCost {
		t.Errorf("Expected average cost %f, got %f", expectedAvgCost, storedCost)
	}
}

func TestCalculateScore(t *testing.T) {
	router := NewRouter(nil)

	// Set up some historical metrics
	router.latencies["openai/gpt-4"] = 200 * time.Millisecond
	router.costs["openai/gpt-4"] = 0.001

	provider := &mockProvider{
		name:   "openai",
		models: []string{"gpt-4"},
		capabilities: provider.Capabilities{
			Tools:    true,
			JSONMode: true,
		},
	}

	policy := &Policy{
		Priority:     5,
		MaxLatencyMS: 1000,
		BudgetUSD:    0.01,
	}

	req := types.ChatRequest{
		Tools: []types.ToolDefinition{
			{Name: "test", Description: "test tool"},
		},
		JSONMode: true,
	}

	score := router.calculateScore(provider, "gpt-4", policy, req)

	// Score should be positive and include:
	// - Base priority (5)
	// - Latency bonus (good latency vs policy limit)
	// - Cost bonus (low cost vs budget)
	// - Capability bonuses (tools + json mode)
	if score <= 5 {
		t.Errorf("Expected score > 5 (base priority), got %f", score)
	}

	// Should be higher than base priority due to bonuses
	expectedMinScore := 5.0 + 2.0 + 1.0 // priority + tools + json_mode
	if score < expectedMinScore {
		t.Errorf("Expected score >= %f, got %f", expectedMinScore, score)
	}
}
