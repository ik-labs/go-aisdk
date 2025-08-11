package types

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessage_JSONSerialization(t *testing.T) {
	msg := Message{
		Role: RoleUser,
		Content: []Content{
			{
				Type: ContentTypeText,
				Data: "Hello, world!",
			},
		},
		Metadata: Metadata{
			"timestamp": time.Now().Unix(),
		},
	}

	// Test serialization
	data, err := json.Marshal(msg)
	require.NoError(t, err)

	// Test deserialization
	var decoded Message
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, msg.Role, decoded.Role)
	assert.Len(t, decoded.Content, 1)
	assert.Equal(t, ContentTypeText, decoded.Content[0].Type)
}

func TestChatRequest_JSONSerialization(t *testing.T) {
	req := ChatRequest{
		Messages: []Message{
			{
				Role: RoleUser,
				Content: []Content{
					{
						Type: ContentTypeText,
						Data: "Test message",
					},
				},
			},
		},
		Model:       "gpt-4o-mini",
		MaxTokens:   1000,
		Temperature: 0.7,
		Stream:      true,
		JSONMode:    false,
		Timeout:     30 * time.Second,
		Metadata: RequestMetadata{
			RequestID: "req_123",
			TenantID:  "tenant_456",
		},
	}

	// Test serialization
	data, err := json.Marshal(req)
	require.NoError(t, err)

	// Test deserialization
	var decoded ChatRequest
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, req.Model, decoded.Model)
	assert.Equal(t, req.MaxTokens, decoded.MaxTokens)
	assert.Equal(t, req.Temperature, decoded.Temperature)
	assert.Equal(t, req.Stream, decoded.Stream)
	assert.Equal(t, req.Metadata.RequestID, decoded.Metadata.RequestID)
}

func TestStreamEvent_JSONSerialization(t *testing.T) {
	event := StreamEvent{
		Type: EventTypeToken,
		Data: TokenEvent{
			Delta:     "Hello",
			RequestID: "req_123",
			Seq:       1,
			Model:     "gpt-4o-mini",
		},
		RequestID: "req_123",
		Seq:       1,
		Model:     "gpt-4o-mini",
		Timestamp: time.Now(),
	}

	// Test serialization
	data, err := json.Marshal(event)
	require.NoError(t, err)

	// Test deserialization
	var decoded StreamEvent
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, event.Type, decoded.Type)
	assert.Equal(t, event.RequestID, decoded.RequestID)
	assert.Equal(t, event.Seq, decoded.Seq)
	assert.Equal(t, event.Model, decoded.Model)
}

func TestChatResponse_JSONSerialization(t *testing.T) {
	resp := ChatResponse{
		ID:    "resp_123",
		Model: "gpt-4o-mini",
		Messages: []Message{
			{
				Role: RoleAssistant,
				Content: []Content{
					{
						Type: ContentTypeText,
						Data: "Hello! How can I help you?",
					},
				},
			},
		},
		Usage: Usage{
			PromptTokens:     10,
			CompletionTokens: 8,
			TotalTokens:      18,
		},
		Cost: Cost{
			USD:       0.001,
			Estimated: false,
			Version:   "2024-01",
		},
		Metadata: ResponseMetadata{
			RequestID:      "req_123",
			RouteID:        "route_456",
			Provider:       "openai",
			Model:          "gpt-4o-mini",
			ProcessingTime: 500 * time.Millisecond,
			FirstTokenTime: 100 * time.Millisecond,
			Cached:         false,
		},
	}

	// Test serialization
	data, err := json.Marshal(resp)
	require.NoError(t, err)

	// Test deserialization
	var decoded ChatResponse
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, resp.ID, decoded.ID)
	assert.Equal(t, resp.Model, decoded.Model)
	assert.Equal(t, resp.Usage.TotalTokens, decoded.Usage.TotalTokens)
	assert.Equal(t, resp.Cost.USD, decoded.Cost.USD)
	assert.Equal(t, resp.Metadata.Provider, decoded.Metadata.Provider)
}