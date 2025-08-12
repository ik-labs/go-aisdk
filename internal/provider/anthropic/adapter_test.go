package anthropic

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

func abs(x float64) float64 {
	return math.Abs(x)
}

func TestNewAdapter(t *testing.T) {
	config := Config{
		APIKey: "test-key",
	}

	adapter := NewAdapter(config)

	if adapter.Name() != "anthropic" {
		t.Errorf("Expected name 'anthropic', got %s", adapter.Name())
	}

	if adapter.apiKey != "test-key" {
		t.Errorf("Expected API key 'test-key', got %s", adapter.apiKey)
	}

	if adapter.baseURL != DefaultBaseURL {
		t.Errorf("Expected base URL %s, got %s", DefaultBaseURL, adapter.baseURL)
	}

	models := adapter.Models()
	if len(models) == 0 {
		t.Error("Expected default models to be set")
	}

	expectedModels := []string{
		"claude-3-5-sonnet-20241022",
		"claude-3-5-haiku-20241022",
		"claude-3-opus-20240229",
		"claude-3-sonnet-20240229",
		"claude-3-haiku-20240307",
	}

	for i, expected := range expectedModels {
		if i >= len(models) || models[i] != expected {
			t.Errorf("Expected model %s at index %d, got %s", expected, i, models[i])
		}
	}
}

func TestCapabilities(t *testing.T) {
	adapter := NewAdapter(Config{})
	caps := adapter.Capabilities()

	if !caps.Tools {
		t.Error("Expected tools capability to be true")
	}

	if caps.JSONMode {
		t.Error("Expected JSON mode capability to be false for Anthropic")
	}

	if !caps.Vision {
		t.Error("Expected vision capability to be true")
	}

	if caps.ParallelToolCalls {
		t.Error("Expected parallel tool calls capability to be false for Anthropic")
	}

	if caps.MaxTokens != 200000 {
		t.Errorf("Expected max tokens 200000, got %d", caps.MaxTokens)
	}

	if caps.StreamGranularity != "token" {
		t.Errorf("Expected stream granularity 'token', got %s", caps.StreamGranularity)
	}
}

func TestCost(t *testing.T) {
	adapter := NewAdapter(Config{})

	testCases := []struct {
		name     string
		usage    types.TokenUsage
		expected types.CostEstimate
	}{
		{
			name: "Claude 3.5 Sonnet",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "claude-3-5-sonnet-20241022",
				Provider:         "anthropic",
			},
			expected: types.CostEstimate{
				PromptCost:     0.003,  // 1000/1000 * 0.003
				CompletionCost: 0.0075, // 500/1000 * 0.015
				TotalCost:      0.0105, // 0.003 + 0.0075
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-01",
			},
		},
		{
			name: "Claude 3.5 Haiku",
			usage: types.TokenUsage{
				PromptTokens:     2000,
				CompletionTokens: 1000,
				Model:            "claude-3-5-haiku-20241022",
				Provider:         "anthropic",
			},
			expected: types.CostEstimate{
				PromptCost:     0.0005,  // 2000/1000 * 0.00025
				CompletionCost: 0.00125, // 1000/1000 * 0.00125
				TotalCost:      0.00175, // 0.0005 + 0.00125
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-01",
			},
		},
		{
			name: "Unknown model defaults to Sonnet",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "unknown-model",
				Provider:         "anthropic",
			},
			expected: types.CostEstimate{
				PromptCost:     0.003,
				CompletionCost: 0.0075,
				TotalCost:      0.0105,
				Currency:       "USD",
				Estimated:      false,
				PricingVersion: "2024-01",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := adapter.Cost(tc.usage)

			if abs(result.PromptCost-tc.expected.PromptCost) > 0.000001 {
				t.Errorf("Expected prompt cost %f, got %f", tc.expected.PromptCost, result.PromptCost)
			}

			if abs(result.CompletionCost-tc.expected.CompletionCost) > 0.000001 {
				t.Errorf("Expected completion cost %f, got %f", tc.expected.CompletionCost, result.CompletionCost)
			}

			if abs(result.TotalCost-tc.expected.TotalCost) > 0.000001 {
				t.Errorf("Expected total cost %f, got %f", tc.expected.TotalCost, result.TotalCost)
			}

			if result.Currency != tc.expected.Currency {
				t.Errorf("Expected currency %s, got %s", tc.expected.Currency, result.Currency)
			}

			if result.Estimated != tc.expected.Estimated {
				t.Errorf("Expected estimated %t, got %t", tc.expected.Estimated, result.Estimated)
			}

			if result.PricingVersion != tc.expected.PricingVersion {
				t.Errorf("Expected pricing version %s, got %s", tc.expected.PricingVersion, result.PricingVersion)
			}
		})
	}
}

func TestConvertRequest(t *testing.T) {
	adapter := NewAdapter(Config{})

	req := types.ChatRequest{
		Model:       "claude-3-5-sonnet-20241022",
		MaxTokens:   1000,
		Temperature: 0.7,
		Messages: []types.Message{
			{
				Role: types.RoleSystem,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "You are a helpful assistant."},
				},
			},
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello, how are you?"},
				},
			},
		},
		Tools: []types.ToolDefinition{
			{
				Name:        "get_weather",
				Description: "Get weather information",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"location": map[string]interface{}{
							"type":        "string",
							"description": "The location to get weather for",
						},
					},
					"required": []string{"location"},
				},
			},
		},
	}

	anthropicReq, err := adapter.convertRequest(req, false)
	if err != nil {
		t.Fatalf("Failed to convert request: %v", err)
	}

	if anthropicReq.Model != "claude-3-5-sonnet-20241022" {
		t.Errorf("Expected model 'claude-3-5-sonnet-20241022', got %s", anthropicReq.Model)
	}

	if anthropicReq.MaxTokens != 1000 {
		t.Errorf("Expected max tokens 1000, got %d", anthropicReq.MaxTokens)
	}

	if anthropicReq.Temperature != 0.7 {
		t.Errorf("Expected temperature 0.7, got %f", anthropicReq.Temperature)
	}

	if anthropicReq.System != "You are a helpful assistant." {
		t.Errorf("Expected system message 'You are a helpful assistant.', got %s", anthropicReq.System)
	}

	if len(anthropicReq.Messages) != 1 {
		t.Errorf("Expected 1 message (system excluded), got %d", len(anthropicReq.Messages))
	}

	if anthropicReq.Messages[0].Role != "user" {
		t.Errorf("Expected first message role 'user', got %s", anthropicReq.Messages[0].Role)
	}

	if len(anthropicReq.Messages[0].Content) != 1 {
		t.Errorf("Expected 1 content block, got %d", len(anthropicReq.Messages[0].Content))
	}

	if anthropicReq.Messages[0].Content[0].Type != "text" {
		t.Errorf("Expected content type 'text', got %s", anthropicReq.Messages[0].Content[0].Type)
	}

	if anthropicReq.Messages[0].Content[0].Text != "Hello, how are you?" {
		t.Errorf("Expected content text 'Hello, how are you?', got %s", anthropicReq.Messages[0].Content[0].Text)
	}

	if len(anthropicReq.Tools) != 1 {
		t.Errorf("Expected 1 tool, got %d", len(anthropicReq.Tools))
	}

	if anthropicReq.Tools[0].Name != "get_weather" {
		t.Errorf("Expected tool name 'get_weather', got %s", anthropicReq.Tools[0].Name)
	}
}

func TestConvertRequestDefaults(t *testing.T) {
	adapter := NewAdapter(Config{})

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

	anthropicReq, err := adapter.convertRequest(req, false)
	if err != nil {
		t.Fatalf("Failed to convert request: %v", err)
	}

	if anthropicReq.Model != DefaultModel {
		t.Errorf("Expected default model %s, got %s", DefaultModel, anthropicReq.Model)
	}

	if anthropicReq.MaxTokens != 4096 {
		t.Errorf("Expected default max tokens 4096, got %d", anthropicReq.MaxTokens)
	}
}

func TestChat(t *testing.T) {
	// Create a test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request headers
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("Expected x-api-key header 'test-key', got %s", r.Header.Get("x-api-key"))
		}

		if r.Header.Get("anthropic-version") != APIVersion {
			t.Errorf("Expected anthropic-version header %s, got %s", APIVersion, r.Header.Get("anthropic-version"))
		}

		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Expected Content-Type 'application/json', got %s", r.Header.Get("Content-Type"))
		}

		// Mock response
		response := AnthropicResponse{
			ID:   "msg_123",
			Type: "message",
			Role: "assistant",
			Content: []AnthropicContent{
				{
					Type: "text",
					Text: "Hello! I'm doing well, thank you for asking.",
				},
			},
			Model:      "claude-3-5-sonnet-20241022",
			StopReason: "end_turn",
			Usage: AnthropicUsage{
				InputTokens:  10,
				OutputTokens: 15,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	// Create adapter with test server
	adapter := NewAdapter(Config{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	req := types.ChatRequest{
		Model: "claude-3-5-sonnet-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello, how are you?"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "test-request-123",
		},
	}

	ctx := context.Background()
	response, err := adapter.Chat(ctx, req)
	if err != nil {
		t.Fatalf("Chat request failed: %v", err)
	}

	if response.ID != "msg_123" {
		t.Errorf("Expected response ID 'msg_123', got %s", response.ID)
	}

	if response.Model != "claude-3-5-sonnet-20241022" {
		t.Errorf("Expected model 'claude-3-5-sonnet-20241022', got %s", response.Model)
	}

	if len(response.Messages) != 1 {
		t.Errorf("Expected 1 message, got %d", len(response.Messages))
	}

	if response.Messages[0].Role != types.RoleAssistant {
		t.Errorf("Expected role 'assistant', got %s", response.Messages[0].Role)
	}

	if len(response.Messages[0].Content) != 1 {
		t.Errorf("Expected 1 content block, got %d", len(response.Messages[0].Content))
	}

	if response.Messages[0].Content[0].Type != types.ContentTypeText {
		t.Errorf("Expected content type 'text', got %s", response.Messages[0].Content[0].Type)
	}

	if response.Messages[0].Content[0].Data != "Hello! I'm doing well, thank you for asking." {
		t.Errorf("Expected content 'Hello! I'm doing well, thank you for asking.', got %s", response.Messages[0].Content[0].Data)
	}

	if response.Usage.PromptTokens != 10 {
		t.Errorf("Expected prompt tokens 10, got %d", response.Usage.PromptTokens)
	}

	if response.Usage.CompletionTokens != 15 {
		t.Errorf("Expected completion tokens 15, got %d", response.Usage.CompletionTokens)
	}

	if response.Usage.TotalTokens != 25 {
		t.Errorf("Expected total tokens 25, got %d", response.Usage.TotalTokens)
	}

	if response.Metadata.RequestID != "test-request-123" {
		t.Errorf("Expected request ID 'test-request-123', got %s", response.Metadata.RequestID)
	}

	if response.Metadata.Provider != "anthropic" {
		t.Errorf("Expected provider 'anthropic', got %s", response.Metadata.Provider)
	}
}

func TestErrorHandling(t *testing.T) {
	testCases := []struct {
		name         string
		statusCode   int
		responseBody string
		expectedCode types.ErrorCode
		expectedTemp bool
	}{
		{
			name:       "Bad Request",
			statusCode: 400,
			responseBody: `{
				"type": "error",
				"error": {
					"type": "invalid_request_error",
					"message": "Invalid request format"
				}
			}`,
			expectedCode: types.ErrInvalidParams,
			expectedTemp: false,
		},
		{
			name:       "Authentication Error",
			statusCode: 401,
			responseBody: `{
				"type": "error",
				"error": {
					"type": "authentication_error",
					"message": "Invalid API key"
				}
			}`,
			expectedCode: types.ErrAuthFailed,
			expectedTemp: false,
		},
		{
			name:       "Rate Limited",
			statusCode: 429,
			responseBody: `{
				"type": "error",
				"error": {
					"type": "rate_limit_error",
					"message": "Rate limit exceeded"
				}
			}`,
			expectedCode: types.ErrRateLimited,
			expectedTemp: true,
		},
		{
			name:       "Server Error",
			statusCode: 500,
			responseBody: `{
				"type": "error",
				"error": {
					"type": "api_error",
					"message": "Internal server error"
				}
			}`,
			expectedCode: types.ErrProviderUnavailable,
			expectedTemp: true,
		},
		{
			name:       "Overloaded",
			statusCode: 529,
			responseBody: `{
				"type": "error",
				"error": {
					"type": "overloaded_error",
					"message": "Service temporarily overloaded"
				}
			}`,
			expectedCode: types.ErrProviderUnavailable,
			expectedTemp: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				w.Write([]byte(tc.responseBody))
			}))
			defer server.Close()

			adapter := NewAdapter(Config{
				APIKey:  "test-key",
				BaseURL: server.URL,
			})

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
			_, err := adapter.Chat(ctx, req)

			if err == nil {
				t.Fatal("Expected error, got nil")
			}

			if !types.IsErrorCode(err, tc.expectedCode) {
				t.Errorf("Expected error code %s, got %v", tc.expectedCode, err)
			}

			if types.IsRetryableError(err) != tc.expectedTemp {
				t.Errorf("Expected temporary %t, got %t", tc.expectedTemp, types.IsRetryableError(err))
			}
		})
	}
}

func TestStream(t *testing.T) {
	// Create a test server that returns streaming response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		// Send streaming events
		events := []string{
			`data: {"type": "message_start", "message": {"id": "msg_123", "type": "message", "role": "assistant", "content": [], "model": "claude-3-5-sonnet-20241022", "usage": {"input_tokens": 10, "output_tokens": 0}}}`,
			`data: {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}}`,
			`data: {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": "Hello"}}`,
			`data: {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": " there!"}}`,
			`data: {"type": "content_block_stop", "index": 0}`,
			`data: {"type": "message_delta", "delta": {"stop_reason": "end_turn"}}`,
			`data: {"type": "message_stop", "usage": {"input_tokens": 10, "output_tokens": 5}}`,
		}

		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(10 * time.Millisecond) // Small delay to simulate streaming
		}
	}))
	defer server.Close()

	adapter := NewAdapter(Config{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	req := types.ChatRequest{
		Model: "claude-3-5-sonnet-20241022",
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "test-stream-123",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := adapter.Stream(ctx, req)
	if err != nil {
		t.Fatalf("Stream request failed: %v", err)
	}
	defer stream.Close()

	var tokens []string
	var doneReceived bool

	for event := range stream.Events() {
		switch event.Type {
		case types.EventTypeToken:
			if tokenEvent, ok := event.Data.(types.TokenEvent); ok {
				tokens = append(tokens, tokenEvent.Delta)
			}
		case types.EventTypeDone:
			doneReceived = true
		case types.EventTypeError:
			t.Errorf("Received error event: %v", event.Data)
		}
	}

	if !doneReceived {
		t.Error("Expected to receive done event")
	}

	expectedText := "Hello there!"
	actualText := strings.Join(tokens, "")
	if actualText != expectedText {
		t.Errorf("Expected text '%s', got '%s'", expectedText, actualText)
	}

	if stream.Err() != nil {
		t.Errorf("Stream error: %v", stream.Err())
	}
}
