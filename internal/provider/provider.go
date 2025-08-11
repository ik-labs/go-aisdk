package provider

import (
	"context"
	"io"

	"github.com/example/go-ai-sdk/internal/types"
)

// Capabilities represents the capabilities of a provider
type Capabilities struct {
	Tools             bool   `json:"tools"`
	JSONMode          bool   `json:"json_mode"`
	Vision            bool   `json:"vision"`
	ParallelToolCalls bool   `json:"parallel_tool_calls"`
	MaxTokens         int    `json:"max_tokens"`
	StreamGranularity string `json:"stream_granularity"` // "token" | "word" | "sentence"
}

// Stream represents a streaming response
type Stream interface {
	// Events returns a channel of streaming events
	Events() <-chan types.StreamEvent
	
	// Close closes the stream and releases resources
	Close() error
	
	// Err returns any error that occurred during streaming
	Err() error
}

// Provider defines the interface that all AI providers must implement
type Provider interface {
	// Chat performs a non-streaming chat completion
	Chat(ctx context.Context, req types.ChatRequest) (*types.ChatResponse, error)
	
	// Stream performs a streaming chat completion
	Stream(ctx context.Context, req types.ChatRequest) (Stream, error)
	
	// Capabilities returns the capabilities of this provider
	Capabilities() Capabilities
	
	// Cost calculates the cost for the given token usage
	Cost(usage types.TokenUsage) types.CostEstimate
	
	// Name returns the name of the provider
	Name() string
	
	// Models returns the list of supported models
	Models() []string
}

// StreamImpl provides a basic implementation of the Stream interface
type StreamImpl struct {
	events <-chan types.StreamEvent
	closer io.Closer
	err    error
}

// NewStream creates a new stream implementation
func NewStream(events <-chan types.StreamEvent, closer io.Closer) Stream {
	return &StreamImpl{
		events: events,
		closer: closer,
	}
}

// Events returns the events channel
func (s *StreamImpl) Events() <-chan types.StreamEvent {
	return s.events
}

// Close closes the stream
func (s *StreamImpl) Close() error {
	if s.closer != nil {
		return s.closer.Close()
	}
	return nil
}

// Err returns any streaming error
func (s *StreamImpl) Err() error {
	return s.err
}

// SetError sets an error on the stream
func (s *StreamImpl) SetError(err error) {
	s.err = err
}