package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewAdapter(t *testing.T) {
	config := Config{
		APIKey: "test-key",
	}

	adapter := NewAdapter(config)

	assert.Equal(t, "openai", adapter.Name())
	assert.Equal(t, "test-key", adapter.apiKey)
	assert.Equal(t, DefaultBaseURL, adapter.baseURL)
	assert.NotNil(t, adapter.httpClient)
	assert.NotEmpty(t, adapter.Models())
}

func TestAdapter_Capabilities(t *testing.T) {
	adapter := NewAdapter(Config{APIKey: "test"})

	caps := adapter.Capabilities()

	assert.True(t, caps.Tools)
	assert.True(t, caps.JSONMode)
	assert.True(t, caps.Vision)
	assert.True(t, caps.ParallelToolCalls)
	assert.Equal(t, 128000, caps.MaxTokens)
	assert.Equal(t, "token", caps.StreamGranularity)
}

func TestAdapter_Cost(t *testing.T) {
	adapter := NewAdapter(Config{APIKey: "test"})

	tests := []struct {
		name     string
		usage    types.TokenUsage
		expected float64
	}{
		{
			name: "gpt-4o-mini",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "gpt-4o-mini",
				Provider:         "openai",
			},
			expected: 0.00015 + 0.0003, // 0.00045
		},
		{
			name: "gpt-4o",
			usage: types.TokenUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				Model:            "gpt-4o",
				Provider:         "openai",
			},
			expected: 0.005 + 0.0075, // 0.0125
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cost := adapter.Cost(tt.usage)

			assert.Equal(t, tt.expected, cost.TotalCost)
			assert.Equal(t, "USD", cost.Currency)
			assert.False(t, cost.Estimated)
			assert.Equal(t, "2024-01", cost.PricingVersion)
		})
	}
}

func TestAdapter_convertRequest(t *testing.T) {
	adapter := NewAdapter(Config{APIKey: "test"})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model:       "gpt-4o-mini",
		MaxTokens:   100,
		Temperature: 0.7,
		Tools: []types.ToolDefinition{
			{
				Name:        "get_weather",
				Description: "Get weather information",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"location": map[string]interface{}{
							"type": "string",
						},
					},
				},
			},
		},
		JSONMode: true,
	}

	openaiReq, err := adapter.convertRequest(req, false)
	require.NoError(t, err)

	assert.Equal(t, "gpt-4o-mini", openaiReq.Model)
	assert.Equal(t, 100, openaiReq.MaxTokens)
	assert.Equal(t, 0.7, openaiReq.Temperature)
	assert.False(t, openaiReq.Stream)
	assert.Len(t, openaiReq.Messages, 1)
	assert.Equal(t, "user", openaiReq.Messages[0].Role)
	assert.Equal(t, "Hello", openaiReq.Messages[0].Content)
	assert.Len(t, openaiReq.Tools, 1)
	assert.Equal(t, "get_weather", openaiReq.Tools[0].Function.Name)
	assert.NotNil(t, openaiReq.ResponseFormat)
	assert.Equal(t, "json_object", openaiReq.ResponseFormat.Type)
}

func TestAdapter_convertMessage(t *testing.T) {
	adapter := NewAdapter(Config{APIKey: "test"})

	tests := []struct {
		name     string
		input    types.Message
		expected OpenAIMessage
	}{
		{
			name: "simple text message",
			input: types.Message{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
			expected: OpenAIMessage{
				Role:    "user",
				Content: "Hello",
			},
		},
		{
			name: "message with tool calls",
			input: types.Message{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "I'll check the weather"},
				},
				ToolCalls: []types.ToolCall{
					{
						ID:        "call_123",
						Name:      "get_weather",
						Arguments: json.RawMessage(`{"location":"NYC"}`),
					},
				},
			},
			expected: OpenAIMessage{
				Role:    "assistant",
				Content: "I'll check the weather",
				ToolCalls: []OpenAIToolCall{
					{
						ID:   "call_123",
						Type: "function",
						Function: OpenAIFunctionCall{
							Name:      "get_weather",
							Arguments: `{"location":"NYC"}`,
						},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := adapter.convertMessage(tt.input)
			require.NoError(t, err)

			assert.Equal(t, tt.expected.Role, result.Role)
			assert.Equal(t, tt.expected.Content, result.Content)
			assert.Equal(t, len(tt.expected.ToolCalls), len(result.ToolCalls))

			if len(tt.expected.ToolCalls) > 0 {
				assert.Equal(t, tt.expected.ToolCalls[0].ID, result.ToolCalls[0].ID)
				assert.Equal(t, tt.expected.ToolCalls[0].Function.Name, result.ToolCalls[0].Function.Name)
			}
		})
	}
}

func TestAdapter_Chat_MockServer(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Mock response
		response := OpenAIChatResponse{
			ID:      "chatcmpl-123",
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   "gpt-4o-mini",
			Choices: []OpenAIChoice{
				{
					Index: 0,
					Message: OpenAIMessage{
						Role:    "assistant",
						Content: "Hello! How can I help you today?",
					},
					FinishReason: "stop",
				},
			},
			Usage: OpenAIUsage{
				PromptTokens:     10,
				CompletionTokens: 9,
				TotalTokens:      19,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	// Create adapter with mock server
	adapter := NewAdapter(Config{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	// Test request
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model: "gpt-4o-mini",
		Metadata: types.RequestMetadata{
			RequestID: "test-123",
		},
	}

	ctx := context.Background()
	resp, err := adapter.Chat(ctx, req)
	require.NoError(t, err)

	assert.Equal(t, "chatcmpl-123", resp.ID)
	assert.Equal(t, "gpt-4o-mini", resp.Model)
	assert.Len(t, resp.Messages, 1)
	assert.Equal(t, types.RoleAssistant, resp.Messages[0].Role)
	assert.Len(t, resp.Messages[0].Content, 1)
	assert.Equal(t, "Hello! How can I help you today?", resp.Messages[0].Content[0].Data)
	assert.Equal(t, 19, resp.Usage.TotalTokens)
	assert.Greater(t, resp.Cost.USD, 0.0)
}

func TestAdapter_Stream_MockServer(t *testing.T) {
	// Create mock streaming server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/chat/completions", r.URL.Path)

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		// Send streaming chunks
		chunks := []string{
			`data: {"id":"chatcmpl-123","object":"chat.completion.chunk","created":1234567890,"model":"gpt-4o-mini","choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-123","object":"chat.completion.chunk","created":1234567890,"model":"gpt-4o-mini","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-123","object":"chat.completion.chunk","created":1234567890,"model":"gpt-4o-mini","choices":[{"index":0,"delta":{"content":" there!"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-123","object":"chat.completion.chunk","created":1234567890,"model":"gpt-4o-mini","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`data: [DONE]`,
		}

		for _, chunk := range chunks {
			w.Write([]byte(chunk + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	// Create adapter with mock server
	adapter := NewAdapter(Config{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	// Test streaming request
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Hello"},
				},
			},
		},
		Model: "gpt-4o-mini",
		Metadata: types.RequestMetadata{
			RequestID: "test-123",
		},
	}

	ctx := context.Background()
	stream, err := adapter.Stream(ctx, req)
	require.NoError(t, err)
	defer stream.Close()

	// Collect events
	var events []types.StreamEvent
	for event := range stream.Events() {
		events = append(events, event)
		if event.Type == types.EventTypeDone {
			break
		}
	}

	// Verify events
	assert.NotEmpty(t, events)

	// Should have token events
	tokenEvents := 0
	for _, event := range events {
		if event.Type == types.EventTypeToken {
			tokenEvents++
		}
	}
	assert.Greater(t, tokenEvents, 0)

	// Last event should be done
	lastEvent := events[len(events)-1]
	assert.Equal(t, types.EventTypeDone, lastEvent.Type)
}

func TestAdapter_handleHTTPError(t *testing.T) {
	adapter := NewAdapter(Config{APIKey: "test"})

	tests := []struct {
		name          string
		statusCode    int
		responseBody  string
		expectedCode  types.ErrorCode
		expectedRetry bool
	}{
		{
			name:          "400 Bad Request",
			statusCode:    400,
			responseBody:  `{"error":{"message":"Invalid request","type":"invalid_request_error"}}`,
			expectedCode:  types.ErrInvalidParams,
			expectedRetry: false,
		},
		{
			name:          "401 Unauthorized",
			statusCode:    401,
			responseBody:  `{"error":{"message":"Invalid API key","type":"authentication_error"}}`,
			expectedCode:  types.ErrAuthFailed,
			expectedRetry: false,
		},
		{
			name:          "429 Rate Limited",
			statusCode:    429,
			responseBody:  `{"error":{"message":"Rate limit exceeded","type":"rate_limit_error"}}`,
			expectedCode:  types.ErrRateLimited,
			expectedRetry: true,
		},
		{
			name:          "500 Server Error",
			statusCode:    500,
			responseBody:  `{"error":{"message":"Internal server error","type":"server_error"}}`,
			expectedCode:  types.ErrProviderUnavailable,
			expectedRetry: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock response
			resp := &http.Response{
				StatusCode: tt.statusCode,
				Body:       io.NopCloser(strings.NewReader(tt.responseBody)),
				Header:     make(http.Header),
			}

			err := adapter.handleHTTPError(resp)
			require.Error(t, err)

			var apiErr *types.APIError
			require.ErrorAs(t, err, &apiErr)

			assert.Equal(t, tt.expectedCode, apiErr.Code)
			assert.Equal(t, tt.expectedRetry, apiErr.Temporary)
		})
	}
}

// Integration tests (require OPENAI_API_KEY environment variable)

func TestAdapter_Integration_Chat(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip("OPENAI_API_KEY not set, skipping integration test")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Say 'Hello, World!' and nothing else."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 10,
		Metadata: types.RequestMetadata{
			RequestID: "integration-test",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	resp, err := adapter.Chat(ctx, req)
	require.NoError(t, err)

	assert.NotEmpty(t, resp.ID)
	assert.Equal(t, "gpt-4o-mini", resp.Model)
	assert.Len(t, resp.Messages, 1)
	assert.Equal(t, types.RoleAssistant, resp.Messages[0].Role)
	assert.NotEmpty(t, resp.Messages[0].Content)
	assert.Greater(t, resp.Usage.TotalTokens, 0)
	assert.Greater(t, resp.Cost.USD, 0.0)
}

func TestAdapter_Integration_Stream(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip("OPENAI_API_KEY not set, skipping integration test")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count from 1 to 5, one number per response."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 20,
		Metadata: types.RequestMetadata{
			RequestID: "integration-stream-test",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	stream, err := adapter.Stream(ctx, req)
	require.NoError(t, err)
	defer stream.Close()

	var events []types.StreamEvent
	tokenCount := 0

	for event := range stream.Events() {
		events = append(events, event)

		if event.Type == types.EventTypeToken {
			tokenCount++
		}

		if event.Type == types.EventTypeDone || event.Type == types.EventTypeError {
			break
		}
	}

	assert.NotEmpty(t, events)
	assert.Greater(t, tokenCount, 0)

	// Last event should be done
	lastEvent := events[len(events)-1]
	assert.Equal(t, types.EventTypeDone, lastEvent.Type)
}

func TestAdapter_Integration_Tools(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip("OPENAI_API_KEY not set, skipping integration test")
	}

	adapter := NewAdapter(Config{
		APIKey: apiKey,
	})

	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "What's the weather like in New York?"},
				},
			},
		},
		Model: "gpt-4o-mini",
		Tools: []types.ToolDefinition{
			{
				Name:        "get_weather",
				Description: "Get current weather information for a location",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"location": map[string]interface{}{
							"type":        "string",
							"description": "The city and state, e.g. San Francisco, CA",
						},
					},
					"required": []string{"location"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "integration-tools-test",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	resp, err := adapter.Chat(ctx, req)
	require.NoError(t, err)

	assert.NotEmpty(t, resp.ID)
	assert.Len(t, resp.Messages, 1)

	// Should have tool calls
	message := resp.Messages[0]
	assert.Equal(t, types.RoleAssistant, message.Role)
	assert.NotEmpty(t, message.ToolCalls)

	toolCall := message.ToolCalls[0]
	assert.Equal(t, "get_weather", toolCall.Name)
	assert.NotEmpty(t, toolCall.ID)
	assert.NotEmpty(t, toolCall.Arguments)

	// Verify arguments can be parsed
	var args map[string]interface{}
	err = json.Unmarshal(toolCall.Arguments, &args)
	require.NoError(t, err)
	assert.Contains(t, args, "location")
}
