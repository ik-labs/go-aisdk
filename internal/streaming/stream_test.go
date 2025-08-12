package streaming

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewStream(t *testing.T) {
	ctx := context.Background()
	config := StreamConfig{
		BufferSize: 50,
		RequestID:  "test-request-123",
		Model:      "test-model",
		Timeout:    5 * time.Second,
	}

	stream := NewStream(ctx, config)
	require.NotNil(t, stream)

	assert.Equal(t, "test-request-123", stream.RequestID())
	assert.NotNil(t, stream.Context())
	assert.NotNil(t, stream.Events())
}

func TestStreamWriter(t *testing.T) {
	ctx := context.Background()
	config := StreamConfig{
		BufferSize: 10,
		RequestID:  "test-request-456",
		Model:      "gpt-4",
	}

	stream := NewStream(ctx, config)
	writer := NewStreamWriter(stream)

	// Test writing different event types
	err := writer.WriteToken("Hello")
	require.NoError(t, err)

	err = writer.WriteToolCall("tc_1", "search", map[string]interface{}{
		"query": "test query",
	})
	require.NoError(t, err)

	err = writer.WriteToolResult("tc_1", map[string]interface{}{
		"result": "test result",
	})
	require.NoError(t, err)

	err = writer.WriteDone(types.Usage{
		PromptTokens:     10,
		CompletionTokens: 20,
		TotalTokens:      30,
	}, types.Cost{
		USD:       0.001,
		Estimated: true,
		Version:   "v1",
	})
	require.NoError(t, err)

	// Read events and verify
	events := make([]types.StreamEvent, 0)
	eventsChan := stream.Events()

	for i := 0; i < 4; i++ {
		select {
		case event := <-eventsChan:
			events = append(events, event)
		case <-time.After(100 * time.Millisecond):
			t.Fatal("Timeout waiting for event")
		}
	}

	// Verify event types and sequence
	expectedTypes := []types.EventType{
		types.EventTypeToken,
		types.EventTypeToolCall,
		types.EventTypeToolResult,
		types.EventTypeDone,
	}

	for i, event := range events {
		assert.Equal(t, expectedTypes[i], event.Type)
		assert.Equal(t, "test-request-456", event.RequestID)
		assert.Equal(t, i+1, event.Seq)
		assert.NotZero(t, event.Timestamp)
	}

	stream.Close()
}

func TestStreamCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	config := StreamConfig{
		BufferSize: 5,
		RequestID:  "test-cancel",
		Model:      "test-model",
	}

	stream := NewStream(ctx, config)
	writer := NewStreamWriter(stream)

	// Write an event
	err := writer.WriteToken("test")
	require.NoError(t, err)

	// Cancel context
	cancel()

	// Wait a bit for cancellation to propagate
	time.Sleep(10 * time.Millisecond)

	// Stream context should be cancelled
	select {
	case <-stream.Context().Done():
		// Expected
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Stream context should be cancelled")
	}

	stream.Close()
}

func TestStreamClose(t *testing.T) {
	ctx := context.Background()
	config := StreamConfig{
		BufferSize: 5,
		RequestID:  "test-close",
		Model:      "test-model",
	}

	stream := NewStream(ctx, config)
	writer := NewStreamWriter(stream)

	// Write an event
	err := writer.WriteToken("test")
	require.NoError(t, err)

	// Close the stream
	err = stream.Close()
	require.NoError(t, err)

	// Closing again should not error
	err = stream.Close()
	assert.NoError(t, err)
}
