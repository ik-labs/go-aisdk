package types

import (
	"encoding/json"
	"time"
)

// MessageRole represents the role of a message sender
type MessageRole string

const (
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleSystem    MessageRole = "system"
	RoleTool      MessageRole = "tool"
)

// ContentType represents the type of content in a message
type ContentType string

const (
	ContentTypeText       ContentType = "text"
	ContentTypeImage      ContentType = "image"
	ContentTypeToolResult ContentType = "tool_result"
)

// Content represents a piece of content within a message
type Content struct {
	Type ContentType `json:"type"`
	Data interface{} `json:"data"`
}

// ToolCall represents a tool invocation request
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Metadata holds additional message metadata
type Metadata map[string]interface{}

// Message represents a chat message
type Message struct {
	Role      MessageRole `json:"role"`
	Content   []Content   `json:"content"`
	ToolCalls []ToolCall  `json:"tool_calls,omitempty"`
	Metadata  Metadata    `json:"metadata,omitempty"`
}

// RequestMetadata holds request-level metadata
type RequestMetadata struct {
	RequestID      string            `json:"request_id,omitempty"`
	TenantID       string            `json:"tenant_id,omitempty"`
	UserID         string            `json:"user_id,omitempty"`
	Tags           map[string]string `json:"tags,omitempty"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
}

// ResponseMetadata holds response-level metadata
type ResponseMetadata struct {
	RequestID      string        `json:"request_id"`
	RouteID        string        `json:"route_id,omitempty"`
	Provider       string        `json:"provider"`
	Model          string        `json:"model"`
	TenantID       string        `json:"tenant_id,omitempty"`
	ProcessingTime time.Duration `json:"processing_time"`
	FirstTokenTime time.Duration `json:"first_token_time,omitempty"`
	Cached         bool          `json:"cached,omitempty"`
}
