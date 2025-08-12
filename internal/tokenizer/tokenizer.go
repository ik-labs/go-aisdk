package tokenizer

import (
	"fmt"
	"strings"

	"github.com/example/go-ai-sdk/internal/types"
)

// TokenEstimator provides token count estimation for different providers
type TokenEstimator interface {
	EstimateTokens(text string) int
	EstimatePromptTokens(messages []types.Message) int
	EstimateCompletionTokens(text string) int
	SupportsModel(model string) bool
}

// TokenizerManager manages token estimation for different providers
type TokenizerManager struct {
	estimators map[string]TokenEstimator
}

// NewTokenizerManager creates a new tokenizer manager
func NewTokenizerManager() *TokenizerManager {
	tm := &TokenizerManager{
		estimators: make(map[string]TokenEstimator),
	}

	// Register default estimators
	tm.estimators["openai"] = NewOpenAIEstimator()
	tm.estimators["anthropic"] = NewAnthropicEstimator()
	tm.estimators["cohere"] = NewCohereEstimator()
	tm.estimators["bedrock"] = NewBedrockEstimator()
	tm.estimators["ollama"] = NewOllamaEstimator()

	return tm
}

// EstimateUsage estimates token usage for a request
func (tm *TokenizerManager) EstimateUsage(provider, model string, messages []types.Message, completion string) types.TokenUsage {
	estimator, exists := tm.estimators[strings.ToLower(provider)]
	if !exists {
		// Fallback to simple word-based estimation
		estimator = NewSimpleEstimator()
	}

	promptTokens := estimator.EstimatePromptTokens(messages)
	completionTokens := estimator.EstimateCompletionTokens(completion)

	return types.TokenUsage{
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		Model:            model,
		Provider:         provider,
	}
}

// GetEstimator returns the estimator for a specific provider
func (tm *TokenizerManager) GetEstimator(provider string) (TokenEstimator, error) {
	estimator, exists := tm.estimators[strings.ToLower(provider)]
	if !exists {
		return nil, fmt.Errorf("no tokenizer available for provider: %s", provider)
	}
	return estimator, nil
}

// OpenAIEstimator implements token estimation for OpenAI models
type OpenAIEstimator struct{}

func NewOpenAIEstimator() *OpenAIEstimator {
	return &OpenAIEstimator{}
}

func (e *OpenAIEstimator) EstimateTokens(text string) int {
	// Simplified estimation based on OpenAI's documented approach
	// Real implementation would use tiktoken or similar
	// Rough approximation: 1 token ≈ 4 characters for English text
	return len(text) / 4
}

func (e *OpenAIEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	// Add base tokens for message formatting
	totalTokens += 3 // Base tokens for chat format

	for _, message := range messages {
		// Add tokens for role and message structure
		totalTokens += 4 // Tokens for message formatting

		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}

		// Add tokens for tool calls if present
		for _, toolCall := range message.ToolCalls {
			totalTokens += e.EstimateTokens(toolCall.Name)
			totalTokens += len(toolCall.Arguments) / 4 // Rough JSON token estimation
		}
	}

	return totalTokens
}

func (e *OpenAIEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *OpenAIEstimator) SupportsModel(model string) bool {
	openaiModels := []string{
		"gpt-4o", "gpt-4o-mini", "gpt-4-turbo", "gpt-3.5-turbo",
		"o1-preview", "o1-mini",
	}

	for _, supportedModel := range openaiModels {
		if model == supportedModel {
			return true
		}
	}
	return false
}

// AnthropicEstimator implements token estimation for Anthropic models
type AnthropicEstimator struct{}

func NewAnthropicEstimator() *AnthropicEstimator {
	return &AnthropicEstimator{}
}

func (e *AnthropicEstimator) EstimateTokens(text string) int {
	// Anthropic's tokenization is similar to OpenAI but slightly different
	// Rough approximation: 1 token ≈ 3.5 characters for English text
	return int(float64(len(text)) / 3.5)
}

func (e *AnthropicEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	// Add base tokens for Claude format
	totalTokens += 5 // Base tokens for Claude chat format

	for _, message := range messages {
		// Add tokens for role and message structure
		totalTokens += 6 // Tokens for Claude message formatting

		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}

		// Add tokens for tool calls
		for _, toolCall := range message.ToolCalls {
			totalTokens += e.EstimateTokens(toolCall.Name)
			totalTokens += int(float64(len(toolCall.Arguments)) / 3.5)
		}
	}

	return totalTokens
}

func (e *AnthropicEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *AnthropicEstimator) SupportsModel(model string) bool {
	anthropicModels := []string{
		"claude-3-opus", "claude-3-sonnet", "claude-3-haiku",
		"claude-3-5-sonnet",
	}

	for _, supportedModel := range anthropicModels {
		if model == supportedModel {
			return true
		}
	}
	return false
}

// CohereEstimator implements token estimation for Cohere models
type CohereEstimator struct{}

func NewCohereEstimator() *CohereEstimator {
	return &CohereEstimator{}
}

func (e *CohereEstimator) EstimateTokens(text string) int {
	// Cohere tokenization approximation
	// Rough approximation: 1 token ≈ 4 characters
	return len(text) / 4
}

func (e *CohereEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	for _, message := range messages {
		totalTokens += 2 // Tokens for message structure

		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}
	}

	return totalTokens
}

func (e *CohereEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *CohereEstimator) SupportsModel(model string) bool {
	cohereModels := []string{
		"command-r-plus", "command-r",
	}

	for _, supportedModel := range cohereModels {
		if model == supportedModel {
			return true
		}
	}
	return false
}

// BedrockEstimator implements token estimation for AWS Bedrock models
type BedrockEstimator struct{}

func NewBedrockEstimator() *BedrockEstimator {
	return &BedrockEstimator{}
}

func (e *BedrockEstimator) EstimateTokens(text string) int {
	// Bedrock models vary, but most are similar to their base models
	// Use a conservative estimate
	return len(text) / 4
}

func (e *BedrockEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	for _, message := range messages {
		totalTokens += 3 // Tokens for message structure

		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}
	}

	return totalTokens
}

func (e *BedrockEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *BedrockEstimator) SupportsModel(model string) bool {
	// Bedrock supports various models with different prefixes
	bedrockPrefixes := []string{
		"anthropic.", "amazon.", "ai21.", "cohere.", "meta.",
	}

	for _, prefix := range bedrockPrefixes {
		if strings.HasPrefix(model, prefix) {
			return true
		}
	}
	return false
}

// OllamaEstimator implements token estimation for Ollama models
type OllamaEstimator struct{}

func NewOllamaEstimator() *OllamaEstimator {
	return &OllamaEstimator{}
}

func (e *OllamaEstimator) EstimateTokens(text string) int {
	// Ollama models vary widely, use a conservative estimate
	return len(text) / 4
}

func (e *OllamaEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	for _, message := range messages {
		totalTokens += 2 // Minimal tokens for message structure

		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}
	}

	return totalTokens
}

func (e *OllamaEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *OllamaEstimator) SupportsModel(model string) bool {
	// Ollama supports any model, so always return true
	return true
}

// SimpleEstimator provides a basic word-based estimation fallback
type SimpleEstimator struct{}

func NewSimpleEstimator() *SimpleEstimator {
	return &SimpleEstimator{}
}

func (e *SimpleEstimator) EstimateTokens(text string) int {
	// Very simple word-based estimation
	// Count words and multiply by 1.3 (average tokens per word)
	words := len(strings.Fields(text))
	return int(float64(words) * 1.3)
}

func (e *SimpleEstimator) EstimatePromptTokens(messages []types.Message) int {
	totalTokens := 0

	for _, message := range messages {
		for _, content := range message.Content {
			if content.Type == "text" {
				if text, ok := content.Data.(string); ok {
					totalTokens += e.EstimateTokens(text)
				}
			}
		}
	}

	return totalTokens
}

func (e *SimpleEstimator) EstimateCompletionTokens(text string) int {
	return e.EstimateTokens(text)
}

func (e *SimpleEstimator) SupportsModel(model string) bool {
	return true // Fallback supports any model
}

// UsageTracker tracks actual vs estimated token usage
type UsageTracker struct {
	actualUsage    map[string]types.TokenUsage // keyed by request ID
	estimatedUsage map[string]types.TokenUsage // keyed by request ID
}

// NewUsageTracker creates a new usage tracker
func NewUsageTracker() *UsageTracker {
	return &UsageTracker{
		actualUsage:    make(map[string]types.TokenUsage),
		estimatedUsage: make(map[string]types.TokenUsage),
	}
}

// RecordEstimated records estimated token usage for a request
func (ut *UsageTracker) RecordEstimated(requestID string, usage types.TokenUsage) {
	ut.estimatedUsage[requestID] = usage
}

// RecordActual records actual token usage from provider response
func (ut *UsageTracker) RecordActual(requestID string, usage types.TokenUsage) {
	ut.actualUsage[requestID] = usage
}

// GetUsage returns the actual usage if available, otherwise estimated
func (ut *UsageTracker) GetUsage(requestID string) (types.TokenUsage, bool) {
	if actual, exists := ut.actualUsage[requestID]; exists {
		return actual, false // not estimated
	}

	if estimated, exists := ut.estimatedUsage[requestID]; exists {
		return estimated, true // estimated
	}

	return types.TokenUsage{}, true // empty usage, marked as estimated
}

// GetAccuracy returns accuracy metrics comparing actual vs estimated usage
func (ut *UsageTracker) GetAccuracy() AccuracyMetrics {
	var totalActualPrompt, totalEstimatedPrompt int
	var totalActualCompletion, totalEstimatedCompletion int
	var samples int

	for requestID, actual := range ut.actualUsage {
		if estimated, exists := ut.estimatedUsage[requestID]; exists {
			totalActualPrompt += actual.PromptTokens
			totalEstimatedPrompt += estimated.PromptTokens
			totalActualCompletion += actual.CompletionTokens
			totalEstimatedCompletion += estimated.CompletionTokens
			samples++
		}
	}

	if samples == 0 {
		return AccuracyMetrics{}
	}

	return AccuracyMetrics{
		PromptAccuracy:     calculateAccuracy(totalActualPrompt, totalEstimatedPrompt),
		CompletionAccuracy: calculateAccuracy(totalActualCompletion, totalEstimatedCompletion),
		Samples:            samples,
	}
}

// AccuracyMetrics represents token estimation accuracy
type AccuracyMetrics struct {
	PromptAccuracy     float64 `json:"prompt_accuracy"`
	CompletionAccuracy float64 `json:"completion_accuracy"`
	Samples            int     `json:"samples"`
}

func calculateAccuracy(actual, estimated int) float64 {
	if actual == 0 && estimated == 0 {
		return 1.0 // Perfect accuracy for zero tokens
	}
	if actual == 0 {
		return 0.0 // Estimated non-zero when actual is zero
	}

	diff := float64(abs(actual - estimated))
	return 1.0 - (diff / float64(actual))
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
