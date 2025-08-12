package streaming

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// SSEWriter handles Server-Sent Events formatting and writing
type SSEWriter struct {
	writer  *bufio.Writer
	flusher http.Flusher
	mu      sync.Mutex
	closed  bool
}

// NewSSEWriter creates a new SSE writer
func NewSSEWriter(w http.ResponseWriter) *SSEWriter {
	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Transfer-Encoding", "chunked")
	w.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering
	w.Header().Set("X-Event-Stream-Version", "1")

	// Enable CORS if needed (should be configurable in production)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")

	flusher, ok := w.(http.Flusher)
	if !ok {
		panic("ResponseWriter does not support flushing")
	}

	return &SSEWriter{
		writer:  bufio.NewWriter(w),
		flusher: flusher,
	}
}

// WriteEvent writes a single SSE event
func (s *SSEWriter) WriteEvent(event types.StreamEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return fmt.Errorf("SSE writer is closed")
	}

	// Marshal the event data to JSON
	data, err := json.Marshal(event.Data)
	if err != nil {
		return fmt.Errorf("failed to marshal event data: %w", err)
	}

	// Write the SSE event format
	if _, err := fmt.Fprintf(s.writer, "event: %s\n", event.Type); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(s.writer, "data: %s\n\n", data); err != nil {
		return err
	}

	// Flush immediately for real-time streaming
	if err := s.writer.Flush(); err != nil {
		return err
	}
	s.flusher.Flush()

	return nil
}

// WriteHeartbeat writes a heartbeat comment to keep the connection alive
func (s *SSEWriter) WriteHeartbeat() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return fmt.Errorf("SSE writer is closed")
	}

	if _, err := s.writer.WriteString(": heartbeat\n\n"); err != nil {
		return err
	}

	if err := s.writer.Flush(); err != nil {
		return err
	}
	s.flusher.Flush()

	return nil
}

// Close closes the SSE writer
func (s *SSEWriter) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true
	return s.writer.Flush()
}

// StreamToSSE streams events from a Stream to an SSE writer with heartbeat
func StreamToSSE(ctx context.Context, stream Stream, sseWriter *SSEWriter, heartbeatInterval time.Duration) error {
	if heartbeatInterval <= 0 {
		heartbeatInterval = 20 * time.Second // Default 20 second heartbeat
	}

	heartbeatTicker := time.NewTicker(heartbeatInterval)
	defer heartbeatTicker.Stop()

	for {
		select {
		case event, ok := <-stream.Events():
			if !ok {
				// Stream closed
				return nil
			}

			if err := sseWriter.WriteEvent(event); err != nil {
				return fmt.Errorf("failed to write SSE event: %w", err)
			}

			// If this is a done or error event, close the stream
			if event.Type == types.EventTypeDone || event.Type == types.EventTypeError {
				return nil
			}

		case <-heartbeatTicker.C:
			if err := sseWriter.WriteHeartbeat(); err != nil {
				return fmt.Errorf("failed to write heartbeat: %w", err)
			}

		case <-ctx.Done():
			return ctx.Err()

		case <-stream.Context().Done():
			return stream.Context().Err()
		}
	}
}

// SSEHandler creates an HTTP handler for SSE streaming
func SSEHandler(streamFunc func(ctx context.Context, req *http.Request) (Stream, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Create SSE writer
		sseWriter := NewSSEWriter(w)
		defer sseWriter.Close()

		// Create stream
		stream, err := streamFunc(r.Context(), r)
		if err != nil {
			// Write error as SSE event
			errorEvent := types.StreamEvent{
				Type: types.EventTypeError,
				Data: types.ErrorEvent{
					Code:    "stream_creation_failed",
					Message: err.Error(),
				},
				RequestID: "unknown",
				Timestamp: time.Now(),
			}
			sseWriter.WriteEvent(errorEvent)
			return
		}
		defer stream.Close()

		// Stream events to SSE
		if err := StreamToSSE(r.Context(), stream, sseWriter, 20*time.Second); err != nil {
			// Log error but don't send to client as stream may be closed
			// In production, this should use structured logging
			fmt.Printf("SSE streaming error: %v\n", err)
		}
	}
}

// WriteRawSSE writes raw SSE data (for custom events)
func (s *SSEWriter) WriteRawSSE(eventType, data string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return fmt.Errorf("SSE writer is closed")
	}

	if eventType != "" {
		if _, err := fmt.Fprintf(s.writer, "event: %s\n", eventType); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(s.writer, "data: %s\n\n", data); err != nil {
		return err
	}

	if err := s.writer.Flush(); err != nil {
		return err
	}
	s.flusher.Flush()

	return nil
}

// SSEEventFormatter provides utilities for formatting SSE events
type SSEEventFormatter struct{}

// FormatTokenEvent formats a token event for SSE
func (f *SSEEventFormatter) FormatTokenEvent(delta, requestID, model string, seq int) string {
	event := types.TokenEvent{
		Delta:     delta,
		RequestID: requestID,
		Seq:       seq,
		Model:     model,
	}

	data, _ := json.Marshal(event)
	return string(data)
}

// FormatErrorEvent formats an error event for SSE
func (f *SSEEventFormatter) FormatErrorEvent(code, message string, retryAfterMS int) string {
	event := types.ErrorEvent{
		Code:         code,
		Message:      message,
		RetryAfterMS: retryAfterMS,
	}

	data, _ := json.Marshal(event)
	return string(data)
}

// FormatDoneEvent formats a done event for SSE
func (f *SSEEventFormatter) FormatDoneEvent(usage types.Usage, cost types.Cost) string {
	event := types.DoneEvent{
		Usage: usage,
		Cost:  cost,
	}

	data, _ := json.Marshal(event)
	return string(data)
}
