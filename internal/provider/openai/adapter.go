package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

const (
	DefaultBaseURL = "https://api.openai.com/v1"
	DefaultModel   = "gpt-4o-mini"
)

// Adapter implements the Provider interface for OpenAI
type Adapter struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	models     []string
}

// Config holds configuration for the OpenAI adapter
type Config struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
	Models     []string
}

// NewAdapter creates a new OpenAI adapter
func NewAdapter(config Config) *Adapter {
	if config.BaseURL == "" {
		config.BaseURL = DefaultBaseURL
	}

	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: 30 * time.Second,
		}
	}

	if len(config.Models) == 0 {
		config.Models = []string{
			"gpt-4o",
			"gpt-4o-mini",
			"gpt-4-turbo",
			"gpt-4",
			"gpt-3.5-turbo",
		}
	}

	return &Adapter{
		apiKey:     config.APIKey,
		baseURL:    config.BaseURL,
		httpClient: config.HTTPClient,
		models:     config.Models,
	}
}

// Name returns the provider name
func (a *Adapter) Name() string {
	return "openai"
}

// Models returns supported models
func (a *Adapter) Models() []string {
	return a.models
}

// Capabilities returns the capabilities of the OpenAI provider
func (a *Adapter) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Tools:             true,
		JSONMode:          true,
		Vision:            true,
		ParallelToolCalls: true,
		MaxTokens:         128000, // GPT-4 context limit
		StreamGranularity: "token",
	}
}

// Chat performs a non-streaming chat completion
func (a *Adapter) Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error) {
	// Convert to OpenAI format
	openaiReq, err := a.convertRequest(req, false)
	if err != nil {
		return nil, types.WrapError(types.ErrInvalidParams, "failed to convert request", err)
	}

	// Make HTTP request
	resp, err := a.makeRequest(ctx, "/chat/completions", openaiReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Parse response
	var openaiResp OpenAIChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&openaiResp); err != nil {
		return nil, types.WrapError(types.ErrProviderUnavailable, "failed to decode response", err)
	}

	// Convert to standard format
	return a.convertResponse(openaiResp, req.Metadata.RequestID)
}

// Stream performs a streaming chat completion
func (a *Adapter) Stream(ctx context.Context, req types.ChatRequest) (provider.Stream, error) {
	// Convert to OpenAI format with streaming enabled
	openaiReq, err := a.convertRequest(req, true)
	if err != nil {
		return nil, types.WrapError(types.ErrInvalidParams, "failed to convert request", err)
	}

	// Make HTTP request
	resp, err := a.makeRequest(ctx, "/chat/completions", openaiReq)
	if err != nil {
		return nil, err
	}

	// Create stream
	streamConfig := streaming.StreamConfig{
		BufferSize: 100,
		RequestID:  req.Metadata.RequestID,
		Model:      req.Model,
		Timeout:    req.Timeout,
	}

	stream := streaming.NewStream(ctx, streamConfig)
	writer := streaming.NewStreamWriter(stream)

	// Create a wrapper that implements provider.Stream
	providerStream := &providerStreamWrapper{
		Stream: stream,
		err:    nil,
	}

	// Start processing the streaming response in a goroutine
	go func() {
		defer resp.Body.Close()
		defer writer.Close()

		if err := a.processStreamingResponse(ctx, resp.Body, writer); err != nil {
			providerStream.setError(err)
			writer.WriteError("stream_error", err.Error(), 0)
		}
	}()

	return providerStream, nil
}

// Cost calculates the cost for the given token usage
func (a *Adapter) Cost(usage types.TokenUsage) types.CostEstimate {
	// OpenAI pricing (as of 2024) - these should be loaded from embedded pricing tables
	var promptCostPer1K, completionCostPer1K float64

	switch usage.Model {
	case "gpt-4o":
		promptCostPer1K = 0.005
		completionCostPer1K = 0.015
	case "gpt-4o-mini":
		promptCostPer1K = 0.00015
		completionCostPer1K = 0.0006
	case "gpt-4-turbo":
		promptCostPer1K = 0.01
		completionCostPer1K = 0.03
	case "gpt-4":
		promptCostPer1K = 0.03
		completionCostPer1K = 0.06
	case "gpt-3.5-turbo":
		promptCostPer1K = 0.0015
		completionCostPer1K = 0.002
	default:
		// Default to GPT-4o-mini pricing
		promptCostPer1K = 0.00015
		completionCostPer1K = 0.0006
	}

	promptCost := float64(usage.PromptTokens) / 1000.0 * promptCostPer1K
	completionCost := float64(usage.CompletionTokens) / 1000.0 * completionCostPer1K

	return types.CostEstimate{
		PromptCost:     promptCost,
		CompletionCost: completionCost,
		TotalCost:      promptCost + completionCost,
		Currency:       "USD",
		Estimated:      false, // OpenAI provides actual token counts
		PricingVersion: "2024-01",
	}
}

// makeRequest makes an HTTP request to the OpenAI API
func (a *Adapter) makeRequest(ctx context.Context, endpoint string, body interface{}) (*http.Response, error) {
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, types.WrapError(types.ErrInvalidParams, "failed to marshal request", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, types.WrapError(types.ErrInvalidParams, "failed to create request", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("User-Agent", "go-ai-sdk/1.0")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, types.WrapError(types.ErrProviderUnavailable, "request failed", err)
	}

	// Handle HTTP error status codes
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, a.handleHTTPError(resp)
	}

	return resp, nil
}

// handleHTTPError converts HTTP errors to API errors
func (a *Adapter) handleHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)

	var openaiErr OpenAIError
	if err := json.Unmarshal(body, &openaiErr); err == nil && openaiErr.Error.Message != "" {
		return a.convertOpenAIError(openaiErr, resp.StatusCode)
	}

	// Fallback to generic error
	switch resp.StatusCode {
	case http.StatusBadRequest:
		return types.NewAPIError(types.ErrInvalidParams, "Bad request")
	case http.StatusUnauthorized:
		return types.NewAPIError(types.ErrAuthFailed, "Authentication failed")
	case http.StatusTooManyRequests:
		retryAfter := a.parseRetryAfter(resp.Header.Get("Retry-After"))
		apiErr := types.NewAPIError(types.ErrRateLimited, "Rate limit exceeded")
		apiErr.Data.RetryAfterMS = retryAfter
		apiErr.Temporary = true
		return apiErr
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		return types.NewAPIError(types.ErrProviderUnavailable, "Provider unavailable")
	default:
		return types.NewAPIError(types.ErrProviderUnavailable, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
}

// parseRetryAfter parses the Retry-After header
func (a *Adapter) parseRetryAfter(retryAfter string) int {
	if retryAfter == "" {
		return 0
	}

	if seconds, err := strconv.Atoi(retryAfter); err == nil {
		return seconds * 1000 // Convert to milliseconds
	}

	return 0
}

// convertOpenAIError converts OpenAI API errors to standard errors
func (a *Adapter) convertOpenAIError(openaiErr OpenAIError, statusCode int) error {
	var code types.ErrorCode
	var temporary bool

	switch openaiErr.Error.Type {
	case "invalid_request_error":
		code = types.ErrInvalidParams
	case "authentication_error":
		code = types.ErrAuthFailed
	case "permission_error":
		code = types.ErrAuthFailed
	case "rate_limit_error":
		code = types.ErrRateLimited
		temporary = true
	case "server_error":
		code = types.ErrProviderUnavailable
		temporary = true
	default:
		switch statusCode {
		case http.StatusBadRequest:
			code = types.ErrInvalidParams
		case http.StatusUnauthorized:
			code = types.ErrAuthFailed
		case http.StatusTooManyRequests:
			code = types.ErrRateLimited
			temporary = true
		default:
			code = types.ErrProviderUnavailable
			temporary = true
		}
	}

	apiErr := types.NewAPIError(code, openaiErr.Error.Message)
	apiErr.Temporary = temporary
	return apiErr
}

// providerStreamWrapper wraps streaming.Stream to implement provider.Stream
type providerStreamWrapper struct {
	streaming.Stream
	err error
}

// Err returns any error that occurred during streaming
func (w *providerStreamWrapper) Err() error {
	return w.err
}

// setError sets an error on the wrapper
func (w *providerStreamWrapper) setError(err error) {
	w.err = err
}

// stripProviderPrefix removes the provider prefix from model names
func (a *Adapter) stripProviderPrefix(modelName string) string {
	// Handle "openai:model" format
	if parts := strings.SplitN(modelName, ":", 2); len(parts) == 2 {
		return parts[1]
	}
	return modelName
}

// RegisterWithRegistry registers the OpenAI adapter with a provider registry
func RegisterWithRegistry(registry *provider.Registry, config Config) error {
	adapter := NewAdapter(config)
	return registry.Register("openai", adapter)
}
