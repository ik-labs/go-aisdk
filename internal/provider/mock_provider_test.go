package provider

import (
	"context"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// TestMockProvider provides a mock implementation of the Provider interface for testing
type TestMockProvider struct {
	name         string
	models       []string
	capabilities Capabilities
}

// NewTestMockProvider creates a new test mock provider
func NewTestMockProvider(name string, models []string, capabilities Capabilities) *TestMockProvider {
	return &TestMockProvider{
		name:         name,
		models:       models,
		capabilities: capabilities,
	}
}

// Name returns the provider name
func (m *TestMockProvider) Name() string {
	return m.name
}

// Models returns the supported models
func (m *TestMockProvider) Models() []string {
	return m.models
}

// Capabilities returns the provider capabilities
func (m *TestMockProvider) Capabilities() Capabilities {
	return m.capabilities
}

// Chat performs a mock chat completion
func (m *TestMockProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	return &types.ChatResponse{
		ID:    "mock-response-id",
		Model: req.Model,
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Mock response"},
				},
			},
		},
		Usage: types.Usage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
		Cost: types.Cost{
			USD:       0.001,
			Estimated: true,
			Version:   "1.0.0",
		},
		Metadata: types.ResponseMetadata{
			RequestID:      req.Metadata.RequestID,
			Provider:       m.name,
			Model:          req.Model,
			ProcessingTime: 100 * time.Millisecond,
		},
	}, nil
}

// Stream performs a mock streaming chat completion
func (m *TestMockProvider) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
	events := make(chan types.StreamEvent, 10)

	go func() {
		defer close(events)

		// Send token events
		tokens := []string{"Mock", " ", "streaming", " ", "response"}
		for i, token := range tokens {
			select {
			case events <- types.StreamEvent{
				Type: types.EventTypeToken,
				Data: types.TokenEvent{
					Delta:     token,
					RequestID: req.Metadata.RequestID,
					Seq:       i + 1,
					Model:     req.Model,
				},
				RequestID: req.Metadata.RequestID,
				Timestamp: time.Now(),
			}:
			case <-ctx.Done():
				return
			}
		}

		// Send done event
		select {
		case events <- types.StreamEvent{
			Type: types.EventTypeDone,
			Data: types.DoneEvent{
				Usage: types.Usage{
					PromptTokens:     10,
					CompletionTokens: 5,
					TotalTokens:      15,
				},
				Cost: types.Cost{
					USD:       0.001,
					Estimated: true,
					Version:   "1.0.0",
				},
			},
			RequestID: req.Metadata.RequestID,
			Timestamp: time.Now(),
		}:
		case <-ctx.Done():
			return
		}
	}()

	return NewStream(events, nil), nil
}

// Cost calculates mock cost estimates
func (m *TestMockProvider) Cost(usage types.TokenUsage) types.CostEstimate {
	promptCost := float64(usage.PromptTokens) * 0.0001
	completionCost := float64(usage.CompletionTokens) * 0.0002

	return types.CostEstimate{
		PromptCost:     promptCost,
		CompletionCost: completionCost,
		TotalCost:      promptCost + completionCost,
		Currency:       "USD",
		Estimated:      true,
		PricingVersion: "1.0.0",
	}
}
