package types

import (
	"time"
)

// ToolDefinition defines a tool that can be called by the AI
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Schema      map[string]interface{} `json:"schema"`
}

// ChatRequest represents a chat completion request
type ChatRequest struct {
	Messages      []Message         `json:"messages"`
	Model         string            `json:"model,omitempty"`
	Tools         []ToolDefinition  `json:"tools,omitempty"`
	MaxTokens     int               `json:"max_tokens,omitempty"`
	Temperature   float64           `json:"temperature,omitempty"`
	TopP          float64           `json:"top_p,omitempty"`
	Stream        bool              `json:"stream,omitempty"`
	JSONMode      bool              `json:"json_mode,omitempty"`
	ResponseFormat map[string]interface{} `json:"response_format,omitempty"`
	Timeout       time.Duration     `json:"timeout,omitempty"`
	Metadata      RequestMetadata   `json:"metadata,omitempty"`
}

// StreamRequest represents a streaming chat request
type StreamRequest struct {
	ChatRequest
	BufferSize int `json:"buffer_size,omitempty"`
}

// Usage represents token usage statistics
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Cost represents cost information
type Cost struct {
	USD       float64 `json:"usd"`
	Estimated bool    `json:"estimated"`
	Version   string  `json:"version"`
}

// CostEstimate represents a cost calculation
type CostEstimate struct {
	PromptCost     float64 `json:"prompt_cost"`
	CompletionCost float64 `json:"completion_cost"`
	TotalCost      float64 `json:"total_cost"`
	Currency       string  `json:"currency"`
	Estimated      bool    `json:"estimated"`
	PricingVersion string  `json:"pricing_version"`
}

// TokenUsage represents token usage for cost calculation
type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	Model            string
	Provider         string
}