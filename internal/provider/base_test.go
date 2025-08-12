package provider

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// BaseAdapterTestSuite contains tests that all provider adapters must pass
type BaseAdapterTestSuite struct {
	Provider Provider
	TestName string
}

// RunBaseAdapterTests executes all base adapter tests
func (suite *BaseAdapterTestSuite) RunBaseAdapterTests(t *testing.T) {
	t.Run(suite.TestName+"/Interface", suite.TestProviderInterface)
	t.Run(suite.TestName+"/Capabilities", suite.TestCapabilities)
	t.Run(suite.TestName+"/Models", suite.TestModels)
	t.Run(suite.TestName+"/BasicChat", suite.TestBasicChat)
	t.Run(suite.TestName+"/StreamingChat", suite.TestStreamingChat)
	t.Run(suite.TestName+"/ErrorHandling", suite.TestErrorHandling)
	t.Run(suite.TestName+"/Timeout", suite.TestTimeout)
	t.Run(suite.TestName+"/CostCalculation", suite.TestCostCalculation)
}

// TestProviderInterface verifies the provider implements the interface correctly
func (suite *BaseAdapterTestSuite) TestProviderInterface(t *testing.T) {
	require.NotNil(t, suite.Provider, "Provider must not be nil")

	// Test Name method
	name := suite.Provider.Name()
	assert.NotEmpty(t, name, "Provider name must not be empty")

	// Test Models method
	models := suite.Provider.Models()
	assert.NotEmpty(t, models, "Provider must support at least one model")

	// Test Capabilities method
	capabilities := suite.Provider.Capabilities()
	assert.NotNil(t, capabilities, "Capabilities must not be nil")
}

// TestCapabilities verifies capability reporting is consistent
func (suite *BaseAdapterTestSuite) TestCapabilities(t *testing.T) {
	capabilities := suite.Provider.Capabilities()

	// MaxTokens should be positive if set
	if capabilities.MaxTokens > 0 {
		assert.Greater(t, capabilities.MaxTokens, 0, "MaxTokens must be positive")
	}

	// StreamGranularity should be valid if set
	if capabilities.StreamGranularity != "" {
		validGranularities := []string{"token", "word", "sentence"}
		assert.Contains(t, validGranularities, capabilities.StreamGranularity,
			"StreamGranularity must be one of: token, word, sentence")
	}
}

// TestModels verifies model listing is consistent
func (suite *BaseAdapterTestSuite) TestModels(t *testing.T) {
	models := suite.Provider.Models()

	assert.NotEmpty(t, models, "Provider must support at least one model")

	// All models should be non-empty strings
	for i, model := range models {
		assert.NotEmpty(t, model, "Model at index %d must not be empty", i)
	}

	// Models should be unique
	modelSet := make(map[string]bool)
	for _, model := range models {
		assert.False(t, modelSet[model], "Model %s appears multiple times", model)
		modelSet[model] = true
	}
}

// TestBasicChat tests non-streaming chat functionality
func (suite *BaseAdapterTestSuite) TestBasicChat(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	models := suite.Provider.Models()
	require.NotEmpty(t, models, "Provider must have at least one model")

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello, respond with exactly 'Hi there!'"},
				},
			},
		},
		Model:       models[0], // Use first available model
		MaxTokens:   50,
		Temperature: 0.1, // Low temperature for consistent responses
		Stream:      false,
	}

	response, err := suite.Provider.Chat(ctx, req)
	require.NoError(t, err, "Chat request should succeed")
	require.NotNil(t, response, "Response should not be nil")

	// Validate response structure
	assert.NotEmpty(t, response.ID, "Response ID should not be empty")
	assert.Equal(t, models[0], response.Model, "Response model should match request")
	assert.NotEmpty(t, response.Messages, "Response should contain messages")

	// Validate usage information
	assert.Greater(t, response.Usage.TotalTokens, 0, "Total tokens should be positive")
	assert.GreaterOrEqual(t, response.Usage.TotalTokens,
		response.Usage.PromptTokens+response.Usage.CompletionTokens,
		"Total tokens should be at least sum of prompt and completion tokens")

	// Validate cost information
	assert.GreaterOrEqual(t, response.Cost.USD, 0.0, "Cost should be non-negative")
}

// TestStreamingChat tests streaming chat functionality
func (suite *BaseAdapterTestSuite) TestStreamingChat(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	models := suite.Provider.Models()
	require.NotEmpty(t, models, "Provider must have at least one model")

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count from 1 to 5"},
				},
			},
		},
		Model:       models[0],
		MaxTokens:   100,
		Temperature: 0.1,
		Stream:      true,
	}

	stream, err := suite.Provider.Stream(ctx, req)
	require.NoError(t, err, "Stream request should succeed")
	require.NotNil(t, stream, "Stream should not be nil")
	defer stream.Close()

	var events []types.StreamEvent
	var tokenCount int
	var gotDone bool

	// Collect events with timeout
	eventCtx, eventCancel := context.WithTimeout(ctx, 20*time.Second)
	defer eventCancel()

	for {
		select {
		case event, ok := <-stream.Events():
			if !ok {
				// Channel closed
				goto validateEvents
			}

			events = append(events, event)

			// Validate event structure
			assert.NotEmpty(t, event.RequestID, "Event should have request ID")
			assert.NotZero(t, event.Timestamp, "Event should have timestamp")

			switch event.Type {
			case types.EventTypeToken:
				tokenCount++
				if tokenData, ok := event.Data.(types.TokenEvent); ok {
					assert.NotEmpty(t, tokenData.Delta, "Token delta should not be empty")
					assert.Equal(t, models[0], tokenData.Model, "Token model should match request")
				}
			case types.EventTypeDone:
				gotDone = true
				if doneData, ok := event.Data.(types.DoneEvent); ok {
					assert.Greater(t, doneData.Usage.TotalTokens, 0, "Done event should have token usage")
					assert.GreaterOrEqual(t, doneData.Cost.USD, 0.0, "Done event should have cost")
				}
				goto validateEvents
			case types.EventTypeError:
				t.Fatalf("Received error event: %v", event.Data)
			}

		case <-eventCtx.Done():
			t.Fatal("Timeout waiting for stream events")
		}
	}

validateEvents:
	assert.NotEmpty(t, events, "Should receive at least one event")
	assert.Greater(t, tokenCount, 0, "Should receive at least one token event")
	assert.True(t, gotDone, "Should receive done event")

	// Check for stream errors
	assert.NoError(t, stream.Err(), "Stream should not have errors")
}

// TestErrorHandling tests error handling and mapping
func (suite *BaseAdapterTestSuite) TestErrorHandling(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	models := suite.Provider.Models()
	require.NotEmpty(t, models, "Provider must have at least one model")

	// Test invalid model
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model:     "invalid-model-name-that-does-not-exist",
		MaxTokens: 50,
		Stream:    false,
	}

	_, err := suite.Provider.Chat(ctx, req)
	assert.Error(t, err, "Should return error for invalid model")

	// Error should be properly typed
	var apiErr *types.APIError
	if assert.ErrorAs(t, err, &apiErr, "Error should be APIError type") {
		assert.NotEmpty(t, apiErr.Code, "Error should have code")
		assert.NotEmpty(t, apiErr.Message, "Error should have message")
	}
}

// TestTimeout tests timeout handling
func (suite *BaseAdapterTestSuite) TestTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// Very short timeout to trigger timeout error
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	models := suite.Provider.Models()
	require.NotEmpty(t, models, "Provider must have at least one model")

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model:     models[0],
		MaxTokens: 50,
		Stream:    false,
	}

	_, err := suite.Provider.Chat(ctx, req)
	assert.Error(t, err, "Should return error for timeout")

	// Should be context deadline exceeded or timeout error
	assert.True(t,
		ctx.Err() != nil || types.IsErrorCode(err, types.ErrTimeout),
		"Error should be timeout related")
}

// TestCostCalculation tests cost calculation functionality
func (suite *BaseAdapterTestSuite) TestCostCalculation(t *testing.T) {
	models := suite.Provider.Models()
	require.NotEmpty(t, models, "Provider must have at least one model")

	usage := types.TokenUsage{
		PromptTokens:     100,
		CompletionTokens: 50,
		Model:            models[0],
		Provider:         suite.Provider.Name(),
	}

	cost := suite.Provider.Cost(usage)

	// Validate cost structure
	assert.GreaterOrEqual(t, cost.TotalCost, 0.0, "Total cost should be non-negative")
	assert.GreaterOrEqual(t, cost.PromptCost, 0.0, "Prompt cost should be non-negative")
	assert.GreaterOrEqual(t, cost.CompletionCost, 0.0, "Completion cost should be non-negative")
	assert.NotEmpty(t, cost.Currency, "Currency should be specified")
	assert.NotEmpty(t, cost.PricingVersion, "Pricing version should be specified")

	// Total cost should be sum of prompt and completion costs
	expectedTotal := cost.PromptCost + cost.CompletionCost
	assert.InDelta(t, expectedTotal, cost.TotalCost, 0.0001,
		"Total cost should equal sum of prompt and completion costs")
}

// CreateConformanceTestSuite creates a standard conformance test suite
func CreateConformanceTestSuite() ConformanceSuite {
	return ConformanceSuite{
		Name:        "Standard Conformance Suite",
		Version:     "1.0.0",
		Description: "Standard conformance tests that all providers must pass",
		Tests: []ConformanceTest{
			{
				Name:        "basic_chat",
				Description: "Basic non-streaming chat completion",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Say 'Hello World' and nothing else."},
							},
						},
					},
					MaxTokens:   20,
					Temperature: 0.1,
					Stream:      false,
				},
				Golden: GoldenResponse{
					ExpectedTokens:  TokenRange{Min: 5, Max: 25},
					ExpectedCost:    CostRange{MinUSD: 0.0, MaxUSD: 0.01},
					ExpectedLatency: 5 * time.Second,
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
					MaxLatency:        10 * time.Second,
				},
				Timeout: 15 * time.Second,
				Tags:    []string{"basic", "chat"},
			},
			{
				Name:        "streaming_chat",
				Description: "Basic streaming chat completion",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Count from 1 to 3."},
							},
						},
					},
					MaxTokens:   50,
					Temperature: 0.1,
					Stream:      true,
				},
				Golden: GoldenResponse{
					ExpectedTokens: TokenRange{Min: 10, Max: 50},
					ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.01},
					RequiredEvents: []types.EventType{
						types.EventTypeToken,
						types.EventTypeDone,
					},
					ContentValidation: ContentValidator{
						MinLength:     3,
						MaxLength:     100,
						RequiredWords: []string{"1", "2", "3"},
					},
				},
				Tolerances: ValidationTolerance{
					TokenCountPercent: 30.0,
					CostPercent:       50.0,
					LatencyPercent:    100.0,
					MaxLatency:        15 * time.Second,
				},
				Timeout: 20 * time.Second,
				Tags:    []string{"streaming", "chat"},
			},
			{
				Name:        "error_handling",
				Description: "Invalid model error handling",
				Request: types.ChatRequest{
					Messages: []types.Message{
						{
							Role: types.RoleUser,
							Content: []types.Content{
								{Type: types.ContentTypeText, Data: "Hello"},
							},
						},
					},
					Model:     "invalid-model-name",
					MaxTokens: 20,
					Stream:    false,
				},
				Golden: GoldenResponse{
					ErrorExpected:     true,
					ExpectedErrorCode: types.ErrInvalidParams,
				},
				Tolerances: ValidationTolerance{},
				Timeout:    10 * time.Second,
				Tags:       []string{"error", "validation"},
			},
		},
	}
}
