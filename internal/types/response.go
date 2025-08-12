package types

import (
	"time"
)

// ChatResponse represents a chat completion response
type ChatResponse struct {
	ID       string           `json:"id"`
	Model    string           `json:"model"`
	Messages []Message        `json:"messages"`
	Usage    Usage            `json:"usage"`
	Cost     Cost             `json:"cost"`
	Metadata ResponseMetadata `json:"metadata"`
}

// EventType represents the type of streaming event
type EventType string

const (
	EventTypeToken               EventType = "token"
	EventTypeToolCall            EventType = "tool_call"
	EventTypeToolResult          EventType = "tool_result"
	EventTypeValidationFailed    EventType = "validation_failed"
	EventTypeError               EventType = "error"
	EventTypeDone                EventType = "done"
	EventTypeCapabilityDowngrade EventType = "capability_downgrade"
	EventTypeHeartbeat           EventType = "heartbeat"
)

// StreamEvent represents a single event in a stream
type StreamEvent struct {
	Type      EventType   `json:"type"`
	Data      interface{} `json:"data"`
	RequestID string      `json:"request_id"`
	Seq       int         `json:"seq,omitempty"`
	Model     string      `json:"model,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

// TokenEvent represents a token streaming event
type TokenEvent struct {
	Delta     string `json:"delta"`
	RequestID string `json:"request_id"`
	Seq       int    `json:"seq"`
	Model     string `json:"model"`
}

// ToolCallEvent represents a tool call event
type ToolCallEvent struct {
	ID   string                 `json:"id"`
	Name string                 `json:"name"`
	Args map[string]interface{} `json:"args"`
}

// ToolResultEvent represents a tool result event
type ToolResultEvent struct {
	ID     string      `json:"id"`
	Result interface{} `json:"result"`
}

// ValidationFailedEvent represents a validation failure
type ValidationFailedEvent struct {
	Path        string `json:"path"`
	Reason      string `json:"reason"`
	SchemaError string `json:"schema_error"`
}

// ErrorEvent represents an error event
type ErrorEvent struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	RetryAfterMS int    `json:"retry_after_ms,omitempty"`
}

// DoneEvent represents completion of a stream
type DoneEvent struct {
	Usage Usage `json:"usage"`
	Cost  Cost  `json:"cost"`
}

// CapabilityDowngradeEvent represents a capability downgrade
type CapabilityDowngradeEvent struct {
	Capability string `json:"capability"`
	Reason     string `json:"reason"`
	Original   string `json:"original"`
	Downgraded string `json:"downgraded"`
}

// HeartbeatEvent represents a heartbeat to keep connections alive
type HeartbeatEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message,omitempty"`
}
