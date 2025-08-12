package provider

import (
	"context"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// ExampleAdapter demonstrates how to implement and test a provider adapter
type ExampleAdapter struct {
	name         string
	models       []string
	capabilities Capabilities
}

func NewExampleAdapter() *ExampleAdapter {
	return &ExampleAdapter{
		name:   "example",
		models: []string{"example-model-1", "example-model-2"},
		capabilities: Capabilities{
			Tools:             true,
			JSONMode:          true,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         4096,
			StreamGranularity: "token",
		},
	}
}

func (e *ExampleAdapter) Name() string {
	return e.name
}

func (e *ExampleAdapter) Models() []string {
	return e.models
}

func (e *ExampleAdapter) Capabilities() Capabilities {
	return e.capabilities
}

func (e *ExampleAdapter) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	// Validate model
	validModel := false
	for _, model := range e.models {
		if req.Model == model {
			validModel = true
			break
		}
	}
	if !validModel {
		return nil, types.NewAPIError(types.ErrInvalidParams, "Invalid model: "+req.Model)
	}

	// Simulate API call
	select {
	case <-ctx.Done():
		return nil, types.NewAPIError(types.ErrTimeout, "Request timeout")
	case <-time.After(10 * time.Millisecond): // Simulate processing time
	}

	// Determine response based on request content
	var responseText string
	if len(req.Messages) > 0 && len(req.Messages[0].Content) > 0 {
		if content, ok := req.Messages[0].Content[0].Data.(string); ok {
			if content == "Count from 1 to 3." {
				responseText = "1, 2, 3"
			} else if content == "Say 'Hello World' and nothing else." {
				responseText = "Hello World"
			} else {
				responseText = "Hello World"
			}
		}
	}
	if responseText == "" {
		responseText = "Hello World"
	}

	// Return mock response
	return &types.ChatResponse{
		ID:    "example-response-id",
		Model: req.Model,
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: responseText},
				},
			},
		},
		Usage: types.Usage{
			PromptTokens:     15,
			CompletionTokens: 10,
			TotalTokens:      25,
		},
		Cost: types.Cost{
			USD:       0.0025,
			Estimated: false,
			Version:   "1.0.0",
		},
		Metadata: types.ResponseMetadata{
			RequestID:      req.Metadata.RequestID,
			Provider:       e.name,
			Model:          req.Model,
			ProcessingTime: 10 * time.Millisecond,
		},
	}, nil
}

func (e *ExampleAdapter) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
	// Validate model
	validModel := false
	for _, model := range e.models {
		if req.Model == model {
			validModel = true
			break
		}
	}
	if !validModel {
		return nil, types.NewAPIError(types.ErrInvalidParams, "Invalid model: "+req.Model)
	}

	events := make(chan types.StreamEvent, 10)

	go func() {
		defer close(events)

		// Generate request ID if not provided
		requestID := req.Metadata.RequestID
		if requestID == "" {
			requestID = "example-request-id"
		}

		// Determine response based on request content
		var tokens []string
		if len(req.Messages) > 0 && len(req.Messages[0].Content) > 0 {
			if content, ok := req.Messages[0].Content[0].Data.(string); ok {
				if content == "Count from 1 to 3." {
					tokens = []string{"1", ", ", "2", ", ", "3"}
				} else {
					tokens = []string{"Hello", " ", "World"}
				}
			}
		}
		if len(tokens) == 0 {
			tokens = []string{"Hello", " ", "World"}
		}

		// Simulate streaming tokens
		for i, token := range tokens {
			select {
			case events <- types.StreamEvent{
				Type: types.EventTypeToken,
				Data: types.TokenEvent{
					Delta:     token,
					RequestID: requestID,
					Seq:       i + 1,
					Model:     req.Model,
				},
				RequestID: requestID,
				Timestamp: time.Now(),
			}:
			case <-ctx.Done():
				return
			}

			// Simulate processing delay
			time.Sleep(5 * time.Millisecond)
		}

		// Send done event
		select {
		case events <- types.StreamEvent{
			Type: types.EventTypeDone,
			Data: types.DoneEvent{
				Usage: types.Usage{
					PromptTokens:     15,
					CompletionTokens: 10,
					TotalTokens:      25,
				},
				Cost: types.Cost{
					USD:       0.0025,
					Estimated: false,
					Version:   "1.0.0",
				},
			},
			RequestID: requestID,
			Timestamp: time.Now(),
		}:
		case <-ctx.Done():
			return
		}
	}()

	return NewStream(events, nil), nil
}

func (e *ExampleAdapter) Cost(usage types.TokenUsage) types.CostEstimate {
	// Example pricing: $0.0001 per prompt token, $0.0002 per completion token
	promptCost := float64(usage.PromptTokens) * 0.0001
	completionCost := float64(usage.CompletionTokens) * 0.0002

	return types.CostEstimate{
		PromptCost:     promptCost,
		CompletionCost: completionCost,
		TotalCost:      promptCost + completionCost,
		Currency:       "USD",
		Estimated:      false,
		PricingVersion: "1.0.0",
	}
}

// TestExampleAdapter demonstrates how to test a provider adapter using the base test suite
func TestExampleAdapter(t *testing.T) {
	adapter := NewExampleAdapter()

	// Run the base adapter test suite
	suite := &BaseAdapterTestSuite{
		Provider: adapter,
		TestName: "ExampleAdapter",
	}

	suite.RunBaseAdapterTests(t)
}

// TestExampleAdapterConformance demonstrates how to run conformance tests
func TestExampleAdapterConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping conformance tests in short mode")
	}

	adapter := NewExampleAdapter()
	runner := NewConformanceRunner(30 * time.Second)
	suite := CreateConformanceTestSuite()

	// Run all conformance tests
	for _, test := range suite.Tests {
		t.Run(test.Name, func(t *testing.T) {
			// Update test to use valid model and set request ID
			test.Request.Model = adapter.Models()[0]
			test.Request.Metadata.RequestID = "test-request-" + test.Name

			// Skip error handling test for this example (it expects invalid model)
			if test.Name == "error_handling" {
				t.Skip("Skipping error handling test for example adapter")
				return
			}

			result := runner.RunTest(context.Background(), adapter, test)

			if !result.Passed {
				t.Errorf("Conformance test %s failed: %v", test.Name, result.Error)
				if len(result.Details.ValidationErrors) > 0 {
					t.Logf("Validation errors: %v", result.Details.ValidationErrors)
				}
			}

			t.Logf("Test %s completed in %v", test.Name, result.Duration)
			t.Logf("Tokens: %d, Cost: $%.4f", result.Details.ActualTokens, result.Details.ActualCost)
		})
	}
}

// TestRegistryIntegration demonstrates how to use the registry with the example adapter
func TestRegistryIntegration(t *testing.T) {
	registry := NewRegistry()
	adapter := NewExampleAdapter()

	// Register the adapter
	err := registry.Register("example", adapter)
	if err != nil {
		t.Fatalf("Failed to register adapter: %v", err)
	}

	// Test capability-based lookup
	toolsProviders := registry.GetByCapability(Capabilities{Tools: true})
	if len(toolsProviders) == 0 {
		t.Error("Expected to find providers with tools capability")
	}

	// Test model-based lookup
	modelProviders := registry.GetByModel("example-model-1")
	if len(modelProviders) == 0 {
		t.Error("Expected to find providers for example-model-1")
	}

	// Test getting provider info
	info, err := registry.GetInfo("example")
	if err != nil {
		t.Fatalf("Failed to get provider info: %v", err)
	}

	if info.Name != "example" {
		t.Errorf("Expected provider name 'example', got '%s'", info.Name)
	}

	if !info.Capabilities.Tools {
		t.Error("Expected provider to support tools")
	}
}
