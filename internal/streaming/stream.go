package streaming

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// Stream represents a streaming interface for AI responses
type Stream interface {
	// Events returns a channel of streaming events
	Events() <-chan types.StreamEvent

	// Close closes the stream and releases resources
	Close() error

	// Context returns the stream's context
	Context() context.Context

	// RequestID returns the request ID for this stream
	RequestID() string
}

// StreamConfig holds configuration for stream creation
type StreamConfig struct {
	BufferSize int
	RequestID  string
	Model      string
	Timeout    time.Duration
}

// DefaultStreamConfig returns default stream configuration
func DefaultStreamConfig() StreamConfig {
	return StreamConfig{
		BufferSize: 100,
		Timeout:    30 * time.Second,
	}
}

// streamImpl implements the Stream interface
type streamImpl struct {
	events    chan types.StreamEvent
	ctx       context.Context
	cancel    context.CancelFunc
	requestID string
	model     string
	seq       int
	mu        sync.RWMutex
	closed    bool
}

// NewStream creates a new stream with the given configuration
func NewStream(ctx context.Context, config StreamConfig) Stream {
	if config.BufferSize <= 0 {
		config.BufferSize = DefaultStreamConfig().BufferSize
	}

	streamCtx, cancel := context.WithCancel(ctx)
	if config.Timeout > 0 {
		streamCtx, cancel = context.WithTimeout(ctx, config.Timeout)
	}

	return &streamImpl{
		events:    make(chan types.StreamEvent, config.BufferSize),
		ctx:       streamCtx,
		cancel:    cancel,
		requestID: config.RequestID,
		model:     config.Model,
		seq:       0,
	}
}

// Events returns the events channel
func (s *streamImpl) Events() <-chan types.StreamEvent {
	return s.events
}

// Close closes the stream
func (s *streamImpl) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true
	s.cancel()
	close(s.events)
	return nil
}

// Context returns the stream context
func (s *streamImpl) Context() context.Context {
	return s.ctx
}

// RequestID returns the request ID
func (s *streamImpl) RequestID() string {
	return s.requestID
}

// Send sends an event to the stream
func (s *streamImpl) Send(eventType types.EventType, data interface{}) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed {
		return fmt.Errorf("stream is closed")
	}

	// Increment sequence number for ordering
	s.seq++

	event := types.StreamEvent{
		Type:      eventType,
		Data:      data,
		RequestID: s.requestID,
		Seq:       s.seq,
		Model:     s.model,
		Timestamp: time.Now(),
	}

	select {
	case s.events <- event:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	default:
		// Channel is full, try to drop oldest event and emit overflow error
		select {
		case <-s.events:
			// Dropped oldest event, now try to send overflow error
			overflowEvent := types.StreamEvent{
				Type: types.EventTypeError,
				Data: types.ErrorEvent{
					Code:    "stream_overflow",
					Message: "Stream buffer overflow, oldest events dropped",
				},
				RequestID: s.requestID,
				Seq:       s.seq,
				Model:     s.model,
				Timestamp: time.Now(),
			}

			select {
			case s.events <- overflowEvent:
				// Successfully sent overflow error, now try original event
				select {
				case s.events <- event:
					return nil
				default:
					// Still can't send, but we've notified about overflow
					return nil
				}
			default:
				// Can't even send overflow error, just try original event
				select {
				case s.events <- event:
					return nil
				default:
					return nil // Don't error, just drop the event
				}
			}
		default:
			// Can't drop any events, just drop this one silently
			return nil
		}
	}
}

// StreamWriter provides methods for writing events to a stream
type StreamWriter interface {
	WriteToken(delta string) error
	WriteToolCall(id, name string, args map[string]interface{}) error
	WriteToolResult(id string, result interface{}) error
	WriteValidationFailed(path, reason, schemaError string) error
	WriteError(code, message string, retryAfterMS int) error
	WriteDone(usage types.Usage, cost types.Cost) error
	WriteCapabilityDowngrade(capability, reason, original, downgraded string) error
	Close() error
}

// streamWriter implements StreamWriter
type streamWriter struct {
	stream *streamImpl
}

// NewStreamWriter creates a new StreamWriter for the given stream
func NewStreamWriter(stream Stream) StreamWriter {
	if impl, ok := stream.(*streamImpl); ok {
		return &streamWriter{stream: impl}
	}

	// Handle wrapped streams
	if wrapper, ok := stream.(*managedStreamWrapper); ok {
		if impl, ok := wrapper.Stream.(*streamImpl); ok {
			return &streamWriter{stream: impl}
		}
	}

	panic("stream must be created with NewStream or managed by StreamManager")
}

// WriteToken writes a token event
func (w *streamWriter) WriteToken(delta string) error {
	return w.stream.Send(types.EventTypeToken, types.TokenEvent{
		Delta:     delta,
		RequestID: w.stream.requestID,
		Seq:       w.stream.seq + 1,
		Model:     w.stream.model,
	})
}

// WriteToolCall writes a tool call event
func (w *streamWriter) WriteToolCall(id, name string, args map[string]interface{}) error {
	return w.stream.Send(types.EventTypeToolCall, types.ToolCallEvent{
		ID:   id,
		Name: name,
		Args: args,
	})
}

// WriteToolResult writes a tool result event
func (w *streamWriter) WriteToolResult(id string, result interface{}) error {
	return w.stream.Send(types.EventTypeToolResult, types.ToolResultEvent{
		ID:     id,
		Result: result,
	})
}

// WriteValidationFailed writes a validation failed event
func (w *streamWriter) WriteValidationFailed(path, reason, schemaError string) error {
	return w.stream.Send(types.EventTypeValidationFailed, types.ValidationFailedEvent{
		Path:        path,
		Reason:      reason,
		SchemaError: schemaError,
	})
}

// WriteError writes an error event
func (w *streamWriter) WriteError(code, message string, retryAfterMS int) error {
	return w.stream.Send(types.EventTypeError, types.ErrorEvent{
		Code:         code,
		Message:      message,
		RetryAfterMS: retryAfterMS,
	})
}

// WriteDone writes a done event
func (w *streamWriter) WriteDone(usage types.Usage, cost types.Cost) error {
	return w.stream.Send(types.EventTypeDone, types.DoneEvent{
		Usage: usage,
		Cost:  cost,
	})
}

// WriteCapabilityDowngrade writes a capability downgrade event
func (w *streamWriter) WriteCapabilityDowngrade(capability, reason, original, downgraded string) error {
	return w.stream.Send(types.EventTypeCapabilityDowngrade, types.CapabilityDowngradeEvent{
		Capability: capability,
		Reason:     reason,
		Original:   original,
		Downgraded: downgraded,
	})
}

// Close closes the underlying stream
func (w *streamWriter) Close() error {
	return w.stream.Close()
}
