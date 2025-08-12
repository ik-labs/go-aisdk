package tokenizer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewTokenizerManager(t *testing.T) {
	tm := NewTokenizerManager()
	assert.NotNil(t, tm)

	// Test that all expected estimators are registered
	providers := []string{"openai", "anthropic", "cohere", "bedrock", "ollama"}
	for _, provider := range providers {
		estimator, err := tm.GetEstimator(provider)
		assert.NoError(t, err)
		assert.NotNil(t, estimator)
	}
}

func TestOpenAIEstimator(t *testing.T) {
	estimator := NewOpenAIEstimator()

	// Test basic token estimation
	text := "Hello, world! This is a test message."
	tokens := estimator.EstimateTokens(text)
	assert.Greater(t, tokens, 0)
	assert.Less(t, tokens, len(text)) // Should be less than character count

	// Test model support
	assert.True(t, estimator.SupportsModel("gpt-4o"))
	assert.True(t, estimator.SupportsModel("gpt-3.5-turbo"))
	assert.False(t, estimator.SupportsModel("claude-3-opus"))

	// Test prompt token estimation
	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "Hello, how are you?"},
			},
		},
		{
			Role: "assistant",
			Content: []types.Content{
				{Type: "text", Data: "I'm doing well, thank you!"},
			},
		},
	}

	promptTokens := estimator.EstimatePromptTokens(messages)
	assert.Greater(t, promptTokens, 0)

	// Should include base tokens for formatting
	textOnlyTokens := estimator.EstimateTokens("Hello, how are you?I'm doing well, thank you!")
	assert.Greater(t, promptTokens, textOnlyTokens)
}

func TestAnthropicEstimator(t *testing.T) {
	estimator := NewAnthropicEstimator()

	// Test basic token estimation
	text := "Hello, world! This is a test message."
	tokens := estimator.EstimateTokens(text)
	assert.Greater(t, tokens, 0)

	// Test model support
	assert.True(t, estimator.SupportsModel("claude-3-opus"))
	assert.True(t, estimator.SupportsModel("claude-3-haiku"))
	assert.False(t, estimator.SupportsModel("gpt-4o"))

	// Test that Anthropic estimation is slightly different from OpenAI
	openaiEstimator := NewOpenAIEstimator()
	openaiTokens := openaiEstimator.EstimateTokens(text)
	anthropicTokens := estimator.EstimateTokens(text)

	// They should be close but not identical
	assert.NotEqual(t, openaiTokens, anthropicTokens)
}

func TestCohereEstimator(t *testing.T) {
	estimator := NewCohereEstimator()

	// Test model support
	assert.True(t, estimator.SupportsModel("command-r-plus"))
	assert.True(t, estimator.SupportsModel("command-r"))
	assert.False(t, estimator.SupportsModel("gpt-4o"))

	// Test token estimation
	text := "This is a test message for Cohere."
	tokens := estimator.EstimateTokens(text)
	assert.Greater(t, tokens, 0)
}

func TestBedrockEstimator(t *testing.T) {
	estimator := NewBedrockEstimator()

	// Test model support with prefixes
	assert.True(t, estimator.SupportsModel("anthropic.claude-3-opus"))
	assert.True(t, estimator.SupportsModel("amazon.titan-text"))
	assert.True(t, estimator.SupportsModel("ai21.j2-ultra"))
	assert.False(t, estimator.SupportsModel("gpt-4o"))

	// Test token estimation
	text := "This is a test message for Bedrock."
	tokens := estimator.EstimateTokens(text)
	assert.Greater(t, tokens, 0)
}

func TestOllamaEstimator(t *testing.T) {
	estimator := NewOllamaEstimator()

	// Test model support (should support any model)
	assert.True(t, estimator.SupportsModel("llama2:7b"))
	assert.True(t, estimator.SupportsModel("mistral:latest"))
	assert.True(t, estimator.SupportsModel("any-model-name"))

	// Test token estimation
	text := "This is a test message for Ollama."
	tokens := estimator.EstimateTokens(text)
	assert.Greater(t, tokens, 0)
}

func TestSimpleEstimator(t *testing.T) {
	estimator := NewSimpleEstimator()

	// Test word-based estimation
	text := "Hello world test message"
	tokens := estimator.EstimateTokens(text)

	// Should be approximately 4 words * 1.3 = ~5 tokens
	assert.Greater(t, tokens, 4)
	assert.Less(t, tokens, 7)

	// Test model support (should support any model)
	assert.True(t, estimator.SupportsModel("any-model"))
}

func TestTokenizerManagerEstimateUsage(t *testing.T) {
	tm := NewTokenizerManager()

	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What is the weather like today?"},
			},
		},
	}

	completion := "The weather is sunny and warm today."

	// Test with OpenAI
	usage := tm.EstimateUsage("openai", "gpt-4o", messages, completion)
	assert.Equal(t, "gpt-4o", usage.Model)
	assert.Equal(t, "openai", usage.Provider)
	assert.Greater(t, usage.PromptTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)

	// Test with unknown provider (should use simple estimator)
	usage = tm.EstimateUsage("unknown", "unknown-model", messages, completion)
	assert.Equal(t, "unknown-model", usage.Model)
	assert.Equal(t, "unknown", usage.Provider)
	assert.Greater(t, usage.PromptTokens, 0)
	assert.Greater(t, usage.CompletionTokens, 0)
}

func TestUsageTracker(t *testing.T) {
	tracker := NewUsageTracker()

	requestID := "test-request-123"

	// Record estimated usage
	estimatedUsage := types.TokenUsage{
		PromptTokens:     100,
		CompletionTokens: 50,
		Model:            "gpt-4o",
		Provider:         "openai",
	}
	tracker.RecordEstimated(requestID, estimatedUsage)

	// Get usage (should return estimated)
	usage, isEstimated := tracker.GetUsage(requestID)
	assert.True(t, isEstimated)
	assert.Equal(t, estimatedUsage, usage)

	// Record actual usage
	actualUsage := types.TokenUsage{
		PromptTokens:     95,
		CompletionTokens: 48,
		Model:            "gpt-4o",
		Provider:         "openai",
	}
	tracker.RecordActual(requestID, actualUsage)

	// Get usage (should now return actual)
	usage, isEstimated = tracker.GetUsage(requestID)
	assert.False(t, isEstimated)
	assert.Equal(t, actualUsage, usage)

	// Test non-existent request
	_, isEstimated = tracker.GetUsage("non-existent")
	assert.True(t, isEstimated) // Should be marked as estimated (empty)
}

func TestUsageTrackerAccuracy(t *testing.T) {
	tracker := NewUsageTracker()

	// Add some test data
	testCases := []struct {
		requestID string
		estimated types.TokenUsage
		actual    types.TokenUsage
	}{
		{
			requestID: "req1",
			estimated: types.TokenUsage{PromptTokens: 100, CompletionTokens: 50},
			actual:    types.TokenUsage{PromptTokens: 95, CompletionTokens: 48},
		},
		{
			requestID: "req2",
			estimated: types.TokenUsage{PromptTokens: 200, CompletionTokens: 100},
			actual:    types.TokenUsage{PromptTokens: 210, CompletionTokens: 105},
		},
		{
			requestID: "req3",
			estimated: types.TokenUsage{PromptTokens: 50, CompletionTokens: 25},
			actual:    types.TokenUsage{PromptTokens: 50, CompletionTokens: 25},
		},
	}

	for _, tc := range testCases {
		tracker.RecordEstimated(tc.requestID, tc.estimated)
		tracker.RecordActual(tc.requestID, tc.actual)
	}

	accuracy := tracker.GetAccuracy()
	assert.Equal(t, 3, accuracy.Samples)
	assert.Greater(t, accuracy.PromptAccuracy, 0.8) // Should be reasonably accurate
	assert.Greater(t, accuracy.CompletionAccuracy, 0.8)
	assert.LessOrEqual(t, accuracy.PromptAccuracy, 1.0)
	assert.LessOrEqual(t, accuracy.CompletionAccuracy, 1.0)
}

func TestAccuracyCalculation(t *testing.T) {
	// Test perfect accuracy
	accuracy := calculateAccuracy(100, 100)
	assert.Equal(t, 1.0, accuracy)

	// Test zero tokens (both actual and estimated)
	accuracy = calculateAccuracy(0, 0)
	assert.Equal(t, 1.0, accuracy)

	// Test estimated non-zero when actual is zero
	accuracy = calculateAccuracy(0, 10)
	assert.Equal(t, 0.0, accuracy)

	// Test 10% error
	accuracy = calculateAccuracy(100, 90)
	assert.Equal(t, 0.9, accuracy)

	// Test overestimation
	accuracy = calculateAccuracy(100, 110)
	assert.Equal(t, 0.9, accuracy)
}

func TestComplexMessageEstimation(t *testing.T) {
	estimator := NewOpenAIEstimator()

	// Test messages with tool calls
	messages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What's the weather in New York?"},
			},
		},
		{
			Role: "assistant",
			ToolCalls: []types.ToolCall{
				{
					ID:        "call_123",
					Name:      "get_weather",
					Arguments: []byte(`{"location": "New York", "unit": "celsius"}`),
				},
			},
		},
		{
			Role: "tool",
			Content: []types.Content{
				{Type: "tool_result", Data: `{"temperature": 22, "condition": "sunny"}`},
			},
		},
	}

	tokens := estimator.EstimatePromptTokens(messages)
	assert.Greater(t, tokens, 0)

	// Should account for tool call overhead
	simpleMessages := []types.Message{
		{
			Role: "user",
			Content: []types.Content{
				{Type: "text", Data: "What's the weather in New York?"},
			},
		},
	}

	simpleTokens := estimator.EstimatePromptTokens(simpleMessages)
	assert.Greater(t, tokens, simpleTokens)
}

func TestProviderSpecificDifferences(t *testing.T) {
	text := "This is a test message to compare tokenization across providers."

	openaiEst := NewOpenAIEstimator()
	anthropicEst := NewAnthropicEstimator()
	cohereEst := NewCohereEstimator()

	openaiTokens := openaiEst.EstimateTokens(text)
	anthropicTokens := anthropicEst.EstimateTokens(text)
	cohereTokens := cohereEst.EstimateTokens(text)

	// All should be positive
	assert.Greater(t, openaiTokens, 0)
	assert.Greater(t, anthropicTokens, 0)
	assert.Greater(t, cohereTokens, 0)

	// Anthropic should be slightly different due to different ratio
	assert.NotEqual(t, openaiTokens, anthropicTokens)

	// They should all be in a reasonable range (not wildly different)
	maxTokens := max(openaiTokens, anthropicTokens, cohereTokens)
	minTokens := min(openaiTokens, anthropicTokens, cohereTokens)
	ratio := float64(maxTokens) / float64(minTokens)
	assert.Less(t, ratio, 2.0) // Should not differ by more than 2x
}

func TestEdgeCases(t *testing.T) {
	estimator := NewOpenAIEstimator()

	// Test empty text
	tokens := estimator.EstimateTokens("")
	assert.Equal(t, 0, tokens)

	// Test very long text
	longText := strings.Repeat("This is a long text. ", 1000)
	tokens = estimator.EstimateTokens(longText)
	assert.Greater(t, tokens, 1000) // Should be substantial

	// Test special characters and unicode
	unicodeText := "Hello 世界! 🌍 Special chars: @#$%^&*()"
	tokens = estimator.EstimateTokens(unicodeText)
	assert.Greater(t, tokens, 0)

	// Test empty messages
	emptyMessages := []types.Message{}
	tokens = estimator.EstimatePromptTokens(emptyMessages)
	assert.GreaterOrEqual(t, tokens, 0) // Should handle gracefully
}

func max(a, b, c int) int {
	if a >= b && a >= c {
		return a
	}
	if b >= c {
		return b
	}
	return c
}

func min(a, b, c int) int {
	if a <= b && a <= c {
		return a
	}
	if b <= c {
		return b
	}
	return c
}
