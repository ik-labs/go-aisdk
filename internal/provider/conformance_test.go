package provider

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// EnhancedMockProvider extends MockProvider with additional functionality for conformance testing
type EnhancedMockProvider struct {
	*MockProvider
	chatFunc   func(context.Context, types.ChatRequest) (*types.ChatResponse, error)
	streamFunc func(context.Context, types.ChatRequest) (Stream, error)
	costFunc   func(types.TokenUsage) types.CostEstimate
}

func NewEnhancedMockProvider(name string, models []string, capabilities Capabilities) *EnhancedMockProvider {
	return &EnhancedMockProvider{
		MockProvider: &MockProvider{
			name:         name,
			models:       models,
			capabilities: capabilities,
		},
	}
}

func (m *EnhancedMockProvider) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	if m.chatFunc != nil {
		return m.chatFunc(ctx, req)
	}
	return &types.ChatResponse{
		ID:    "test-response-id",
		Model: req.Model,
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello World"},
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
	}, nil
}

func (m *EnhancedMockProvider) Stream(ctx context.Context, req types.ChatRequest) (Stream, error) {
	if m.streamFunc != nil {
		return m.streamFunc(ctx, req)
	}

	// Create a mock stream
	events := make(chan types.StreamEvent, 10)

	go func() {
		defer close(events)

		// Send token events
		for i, token := range []string{"Hello", " ", "World"} {
			select {
			case events <- types.StreamEvent{
				Type: types.EventTypeToken,
				Data: types.TokenEvent{
					Delta:     token,
					RequestID: "test-request-id",
					Seq:       i + 1,
					Model:     req.Model,
				},
				RequestID: "test-request-id",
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
			RequestID: "test-request-id",
			Timestamp: time.Now(),
		}:
		case <-ctx.Done():
			return
		}
	}()

	return NewStream(events, nil), nil
}

func (m *EnhancedMockProvider) Cost(usage types.TokenUsage) types.CostEstimate {
	if m.costFunc != nil {
		return m.costFunc(usage)
	}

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

func TestConformanceRunner(t *testing.T) {
	// Create a mock provider
	provider := NewEnhancedMockProvider(
		"test-provider",
		[]string{"test-model-1", "test-model-2"},
		Capabilities{
			Tools:             true,
			JSONMode:          true,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         4096,
			StreamGranularity: "token",
		},
	)

	runner := NewConformanceRunner(30 * time.Second)

	t.Run("BasicChatTest", func(t *testing.T) {
		test := ConformanceTest{
			Name:        "basic_chat_test",
			Description: "Test basic chat functionality",
			Request: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Say 'Hello World'"},
						},
					},
				},
				Model:       "test-model-1",
				MaxTokens:   20,
				Temperature: 0.1,
				Stream:      false,
			},
			Golden: GoldenResponse{
				ExpectedTokens: TokenRange{Min: 10, Max: 20},
				ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.01},
				ContentValidation: ContentValidator{
					MinLength:     5,
					MaxLength:     50,
					RequiredWords: []string{"Hello", "World"},
				},
			},
			Tolerances: ValidationTolerance{
				TokenCountPercent: 20.0,
				CostPercent:       50.0,
				LatencyPercent:    100.0,
				MaxLatency:        5 * time.Second,
			},
			Timeout: 10 * time.Second,
		}

		result := runner.RunTest(context.Background(), provider, test)

		assert.True(t, result.Passed, "Test should pass")
		assert.NoError(t, result.Error, "Test should not have errors")
		assert.Greater(t, result.Duration, time.Duration(0), "Test should have measurable duration")
		assert.Equal(t, 15, result.Details.ActualTokens, "Should report correct token count")
		assert.Equal(t, 0.001, result.Details.ActualCost, "Should report correct cost")
	})

	t.Run("StreamingChatTest", func(t *testing.T) {
		test := ConformanceTest{
			Name:        "streaming_chat_test",
			Description: "Test streaming chat functionality",
			Request: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Say 'Hello World'"},
						},
					},
				},
				Model:       "test-model-1",
				MaxTokens:   20,
				Temperature: 0.1,
				Stream:      true,
			},
			Golden: GoldenResponse{
				ExpectedTokens: TokenRange{Min: 10, Max: 20},
				ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.01},
				RequiredEvents: []types.EventType{
					types.EventTypeToken,
					types.EventTypeDone,
				},
				ContentValidation: ContentValidator{
					MinLength:     5,
					MaxLength:     50,
					RequiredWords: []string{"Hello", "World"},
				},
			},
			Tolerances: ValidationTolerance{
				TokenCountPercent: 20.0,
				CostPercent:       50.0,
				LatencyPercent:    100.0,
				MaxLatency:        5 * time.Second,
			},
			Timeout: 10 * time.Second,
		}

		result := runner.RunTest(context.Background(), provider, test)

		assert.True(t, result.Passed, "Streaming test should pass")
		assert.NoError(t, result.Error, "Streaming test should not have errors")
		assert.Contains(t, result.Details.EventsReceived, types.EventTypeToken, "Should receive token events")
		assert.Contains(t, result.Details.EventsReceived, types.EventTypeDone, "Should receive done event")
	})

	t.Run("ErrorHandlingTest", func(t *testing.T) {
		// Create provider that returns errors for invalid models
		errorProvider := NewEnhancedMockProvider(
			"error-provider",
			[]string{"valid-model"},
			Capabilities{
				Tools:             false,
				JSONMode:          false,
				Vision:            false,
				ParallelToolCalls: false,
				MaxTokens:         1000,
				StreamGranularity: "token",
			},
		)

		errorProvider.chatFunc = func(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
			if req.Model != "valid-model" {
				return nil, types.NewAPIError(types.ErrInvalidParams, "Invalid model")
			}
			return &types.ChatResponse{}, nil
		}

		test := ConformanceTest{
			Name:        "error_handling_test",
			Description: "Test error handling for invalid model",
			Request: types.ChatRequest{
				Messages: []types.Message{
					{
						Role: types.RoleUser,
						Content: []types.Content{
							{Type: types.ContentTypeText, Data: "Hello"},
						},
					},
				},
				Model:     "invalid-model",
				MaxTokens: 20,
				Stream:    false,
			},
			Golden: GoldenResponse{
				ErrorExpected:     true,
				ExpectedErrorCode: types.ErrInvalidParams,
			},
			Tolerances: ValidationTolerance{},
			Timeout:    5 * time.Second,
		}

		result := runner.RunTest(context.Background(), errorProvider, test)

		assert.True(t, result.Passed, "Error handling test should pass")
		assert.NoError(t, result.Error, "Error handling test should not have validation errors")
	})
}

func TestConformanceSuite(t *testing.T) {
	suite := CreateConformanceTestSuite()

	assert.Equal(t, "Standard Conformance Suite", suite.Name)
	assert.Equal(t, "1.0.0", suite.Version)
	assert.NotEmpty(t, suite.Tests, "Suite should contain tests")

	// Validate test structure
	for i, test := range suite.Tests {
		assert.NotEmpty(t, test.Name, "Test %d should have name", i)
		assert.NotEmpty(t, test.Description, "Test %d should have description", i)
		assert.NotEmpty(t, test.Request.Messages, "Test %d should have messages", i)
		assert.Greater(t, test.Timeout, time.Duration(0), "Test %d should have timeout", i)
	}
}

func TestRegistryWithCapabilities(t *testing.T) {
	registry := NewRegistry()

	// Create providers with different capabilities
	provider1 := &MockProvider{
		name:   "provider-1",
		models: []string{"model-1a", "model-1b"},
		capabilities: Capabilities{
			Tools:             true,
			JSONMode:          true,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         4096,
			StreamGranularity: "token",
		},
	}

	provider2 := &MockProvider{
		name:   "provider-2",
		models: []string{"model-2a"},
		capabilities: Capabilities{
			Tools:             false,
			JSONMode:          true,
			Vision:            true,
			ParallelToolCalls: false,
			MaxTokens:         8192,
			StreamGranularity: "word",
		},
	}

	// Register providers
	err := registry.Register("provider-1", provider1)
	require.NoError(t, err)

	err = registry.Register("provider-2", provider2)
	require.NoError(t, err)

	t.Run("GetByCapability", func(t *testing.T) {
		// Find providers with tools support
		toolsProviders := registry.GetByCapability(Capabilities{Tools: true})
		assert.Len(t, toolsProviders, 1)
		assert.Equal(t, "provider-1", toolsProviders[0].Name)

		// Find providers with vision support
		visionProviders := registry.GetByCapability(Capabilities{Vision: true})
		assert.Len(t, visionProviders, 1)
		assert.Equal(t, "provider-2", visionProviders[0].Name)

		// Find providers with JSON mode (both should match)
		jsonProviders := registry.GetByCapability(Capabilities{JSONMode: true})
		assert.Len(t, jsonProviders, 2)

		// Find providers with high token limit
		highTokenProviders := registry.GetByCapability(Capabilities{MaxTokens: 8000})
		assert.Len(t, highTokenProviders, 1)
		assert.Equal(t, "provider-2", highTokenProviders[0].Name)
	})

	t.Run("GetByModel", func(t *testing.T) {
		// Find provider for specific model
		modelProviders := registry.GetByModel("model-1a")
		assert.Len(t, modelProviders, 1)
		assert.Equal(t, "provider-1", modelProviders[0].Name)

		// Find provider for model that doesn't exist
		noProviders := registry.GetByModel("nonexistent-model")
		assert.Len(t, noProviders, 0)
	})

	t.Run("ListAll", func(t *testing.T) {
		allProviders := registry.ListAll()
		assert.Len(t, allProviders, 2)

		// Check that we get copies, not original references
		allProviders[0].Models = append(allProviders[0].Models, "modified")

		// Original should be unchanged
		info, err := registry.GetInfo("provider-1")
		require.NoError(t, err)
		assert.NotContains(t, info.Models, "modified")
	})
}
