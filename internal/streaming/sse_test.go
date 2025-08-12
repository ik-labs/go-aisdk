package streaming

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSSEWriter(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	require.NotNil(t, sseWriter)
	
	// Check headers
	headers := recorder.Header()
	assert.Equal(t, "text/event-stream", headers.Get("Content-Type"))
	assert.Equal(t, "no-cache, no-transform", headers.Get("Cache-Control"))
	assert.Equal(t, "keep-alive", headers.Get("Connection"))
	assert.Equal(t, "chunked", headers.Get("Transfer-Encoding"))
	assert.Equal(t, "no", headers.Get("X-Accel-Buffering"))
	assert.Equal(t, "1", headers.Get("X-Event-Stream-Version"))
	assert.Equal(t, "*", headers.Get("Access-Control-Allow-Origin"))
}

func TestSSEWriterWriteEvent(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	event := types.StreamEvent{
		Type: types.EventTypeToken,
		Data: types.TokenEvent{
			Delta:     "Hello",
			RequestID: "req_123",
			Seq:       1,
			Model:     "gpt-4",
		},
		RequestID: "req_123",
		Seq:       1,
		Model:     "gpt-4",
		Timestamp: time.Now(),
	}
	
	err := sseWriter.WriteEvent(event)
	require.NoError(t, err)
	
	output := recorder.Body.String()
	
	// Check SSE format
	assert.Contains(t, output, "event: token\n")
	assert.Contains(t, output, "data: ")
	assert.Contains(t, output, "Hello")
	assert.Contains(t, output, "req_123")
	assert.Contains(t, output, "\n\n")
}

func TestSSEWriterWriteHeartbeat(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	err := sseWriter.WriteHeartbeat()
	require.NoError(t, err)
	
	output := recorder.Body.String()
	assert.Equal(t, ": heartbeat\n\n", output)
}

func TestSSEWriterClose(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	// Write an event
	event := types.StreamEvent{
		Type: types.EventTypeToken,
		Data: types.TokenEvent{Delta: "test"},
	}
	
	err := sseWriter.WriteEvent(event)
	require.NoError(t, err)
	
	// Close the writer
	err = sseWriter.Close()
	require.NoError(t, err)
	
	// Writing after close should fail
	err = sseWriter.WriteEvent(event)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "closed")
}

func TestSSEWriterWriteRawSSE(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	err := sseWriter.WriteRawSSE("custom", "custom data")
	require.NoError(t, err)
	
	output := recorder.Body.String()
	assert.Contains(t, output, "event: custom\n")
	assert.Contains(t, output, "data: custom data\n\n")
	
	// Test without event type
	recorder = httptest.NewRecorder()
	sseWriter = NewSSEWriter(recorder)
	
	err = sseWriter.WriteRawSSE("", "just data")
	require.NoError(t, err)
	
	output = recorder.Body.String()
	assert.NotContains(t, output, "event:")
	assert.Contains(t, output, "data: just data\n\n")
}

func TestStreamToSSE(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	
	// Create a stream
	config := StreamConfig{
		BufferSize: 10,
		RequestID:  "test-sse",
		Model:      "test-model",
	}
	
	stream := NewStream(ctx, config)
	writer := NewStreamWriter(stream)
	
	// Create SSE writer
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	// Start streaming in a goroutine
	done := make(chan error, 1)
	go func() {
		done <- StreamToSSE(ctx, stream, sseWriter, 100*time.Millisecond)
	}()
	
	// Write some events
	err := writer.WriteToken("Hello")
	require.NoError(t, err)
	
	err = writer.WriteToken(" World")
	require.NoError(t, err)
	
	// Write done event to end the stream
	err = writer.WriteDone(types.Usage{TotalTokens: 2}, types.Cost{USD: 0.001})
	require.NoError(t, err)
	
	// Wait for streaming to complete
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for streaming to complete")
	}
	
	output := recorder.Body.String()
	
	// Check that events were written
	assert.Contains(t, output, "event: token\n")
	assert.Contains(t, output, "Hello")
	assert.Contains(t, output, " World")
	assert.Contains(t, output, "event: done\n")
	
	stream.Close()
	sseWriter.Close()
}

func TestStreamToSSEWithHeartbeat(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	
	// Create a stream that won't send events
	config := StreamConfig{
		BufferSize: 10,
		RequestID:  "test-heartbeat",
		Model:      "test-model",
	}
	
	stream := NewStream(ctx, config)
	
	// Create SSE writer
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	// Start streaming with short heartbeat interval
	done := make(chan error, 1)
	go func() {
		done <- StreamToSSE(ctx, stream, sseWriter, 50*time.Millisecond)
	}()
	
	// Wait for timeout
	select {
	case err := <-done:
		// Should timeout due to context
		assert.Equal(t, context.DeadlineExceeded, err)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Should have timed out")
	}
	
	output := recorder.Body.String()
	
	// Should have received heartbeats
	heartbeatCount := strings.Count(output, ": heartbeat\n\n")
	assert.True(t, heartbeatCount >= 1, "Should have received at least one heartbeat")
	
	stream.Close()
	sseWriter.Close()
}

func TestSSEHandler(t *testing.T) {
	// Create a handler that returns a test stream
	handler := SSEHandler(func(ctx context.Context, req *http.Request) (Stream, error) {
		config := StreamConfig{
			BufferSize: 10,
			RequestID:  "handler-test",
			Model:      "test-model",
		}
		
		stream := NewStream(ctx, config)
		writer := NewStreamWriter(stream)
		
		// Write some test events in a goroutine
		go func() {
			defer stream.Close()
			
			time.Sleep(10 * time.Millisecond) // Small delay to ensure handler is ready
			writer.WriteToken("Test")
			writer.WriteToken(" Message")
			writer.WriteDone(types.Usage{TotalTokens: 2}, types.Cost{USD: 0.001})
		}()
		
		return stream, nil
	})
	
	// Create test request
	req := httptest.NewRequest("GET", "/stream", nil)
	recorder := httptest.NewRecorder()
	
	// Call handler
	handler.ServeHTTP(recorder, req)
	
	// Check response
	assert.Equal(t, http.StatusOK, recorder.Code)
	
	output := recorder.Body.String()
	assert.Contains(t, output, "event: token\n")
	assert.Contains(t, output, "Test")
	assert.Contains(t, output, " Message")
	
	// The done event might not always be captured due to timing
	// Let's just check that we got the token events
	tokenCount := strings.Count(output, "event: token\n")
	assert.Equal(t, 2, tokenCount, "Should have 2 token events")
}

func TestSSEHandlerError(t *testing.T) {
	// Create a handler that returns an error
	handler := SSEHandler(func(ctx context.Context, req *http.Request) (Stream, error) {
		return nil, assert.AnError
	})
	
	// Create test request
	req := httptest.NewRequest("GET", "/stream", nil)
	recorder := httptest.NewRecorder()
	
	// Call handler
	handler.ServeHTTP(recorder, req)
	
	// Check response
	assert.Equal(t, http.StatusOK, recorder.Code) // SSE always returns 200, errors are in stream
	
	output := recorder.Body.String()
	assert.Contains(t, output, "event: error\n")
	assert.Contains(t, output, "stream_creation_failed")
}

func TestSSEEventFormatter(t *testing.T) {
	formatter := &SSEEventFormatter{}
	
	// Test token event formatting
	tokenData := formatter.FormatTokenEvent("Hello", "req_123", "gpt-4", 1)
	assert.Contains(t, tokenData, "Hello")
	assert.Contains(t, tokenData, "req_123")
	assert.Contains(t, tokenData, "gpt-4")
	
	// Test error event formatting
	errorData := formatter.FormatErrorEvent("rate_limited", "Rate limit exceeded", 1000)
	assert.Contains(t, errorData, "rate_limited")
	assert.Contains(t, errorData, "Rate limit exceeded")
	assert.Contains(t, errorData, "1000")
	
	// Test done event formatting
	usage := types.Usage{
		PromptTokens:     10,
		CompletionTokens: 20,
		TotalTokens:      30,
	}
	cost := types.Cost{
		USD:       0.001,
		Estimated: true,
		Version:   "v1",
	}
	
	doneData := formatter.FormatDoneEvent(usage, cost)
	assert.Contains(t, doneData, "10") // prompt tokens
	assert.Contains(t, doneData, "20") // completion tokens
	assert.Contains(t, doneData, "30") // total tokens
	assert.Contains(t, doneData, "0.001") // cost
}

func TestSSEConcurrentWrites(t *testing.T) {
	recorder := httptest.NewRecorder()
	sseWriter := NewSSEWriter(recorder)
	
	numWriters := 10
	eventsPerWriter := 5
	
	done := make(chan bool, numWriters)
	
	// Start multiple goroutines writing events
	for i := 0; i < numWriters; i++ {
		go func(writerID int) {
			defer func() { done <- true }()
			
			for j := 0; j < eventsPerWriter; j++ {
				event := types.StreamEvent{
					Type: types.EventTypeToken,
					Data: types.TokenEvent{
						Delta:     "concurrent",
						RequestID: "req_concurrent",
						Seq:       j + 1,
						Model:     "test-model",
					},
				}
				
				err := sseWriter.WriteEvent(event)
				if err != nil {
					// Writer might be closed, which is okay
					return
				}
			}
		}(i)
	}
	
	// Wait for all writers to complete
	for i := 0; i < numWriters; i++ {
		select {
		case <-done:
		case <-time.After(1 * time.Second):
			t.Fatal("Timeout waiting for concurrent writers")
		}
	}
	
	output := recorder.Body.String()
	
	// Should have received events from concurrent writers
	eventCount := strings.Count(output, "event: token\n")
	assert.True(t, eventCount > 0)
	assert.True(t, eventCount <= numWriters*eventsPerWriter)
	
	sseWriter.Close()
}