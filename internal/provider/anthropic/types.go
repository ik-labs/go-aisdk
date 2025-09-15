package anthropic

import (
	"encoding/json"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// Anthropic API request/response types

// AnthropicRequest represents an Anthropic messages request
type AnthropicRequest struct {
	Model         string             `json:"model"`
	MaxTokens     int                `json:"max_tokens"`
	Messages      []AnthropicMessage `json:"messages"`
	System        string             `json:"system,omitempty"`
	Temperature   float64            `json:"temperature,omitempty"`
	TopP          float64            `json:"top_p,omitempty"`
	TopK          int                `json:"top_k,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	Tools         []AnthropicTool    `json:"tools,omitempty"`
}

// AnthropicMessage represents a message in Anthropic format
type AnthropicMessage struct {
	Role    string             `json:"role"`
	Content []AnthropicContent `json:"content"`
}

// AnthropicContent represents content within a message
type AnthropicContent struct {
	Type      string                 `json:"type"`
	Text      string                 `json:"text,omitempty"`
	Source    *AnthropicImageSource  `json:"source,omitempty"`
	ToolUseID string                 `json:"tool_use_id,omitempty"`
	Name      string                 `json:"name,omitempty"`
	Input     map[string]interface{} `json:"input,omitempty"`
	Content   string                 `json:"content,omitempty"`
	IsError   bool                   `json:"is_error,omitempty"`
}

// AnthropicImageSource represents an image source in Anthropic format
type AnthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// AnthropicTool represents a tool definition in Anthropic format
type AnthropicTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// Anthropic API response types

// AnthropicResponse represents an Anthropic messages response
type AnthropicResponse struct {
	ID           string             `json:"id"`
	Type         string             `json:"type"`
	Role         string             `json:"role"`
	Content      []AnthropicContent `json:"content"`
	Model        string             `json:"model"`
	StopReason   string             `json:"stop_reason,omitempty"`
	StopSequence string             `json:"stop_sequence,omitempty"`
	Usage        AnthropicUsage     `json:"usage"`
}

// AnthropicUsage represents token usage information
type AnthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// Anthropic streaming response types

// AnthropicStreamEvent represents a streaming event
type AnthropicStreamEvent struct {
	Type  string      `json:"type"`
	Index int         `json:"index,omitempty"`
	Delta interface{} `json:"delta,omitempty"`
	// Additional fields for different event types
	Message      *AnthropicResponse `json:"message,omitempty"`
	ContentBlock *AnthropicContent  `json:"content_block,omitempty"`
	Usage        *AnthropicUsage    `json:"usage,omitempty"`
}

// AnthropicStreamDelta represents delta content in streaming
type AnthropicStreamDelta struct {
	Type         string                 `json:"type,omitempty"`
	Text         string                 `json:"text,omitempty"`
	PartialJSON  string                 `json:"partial_json,omitempty"`
	StopReason   string                 `json:"stop_reason,omitempty"`
	StopSequence string                 `json:"stop_sequence,omitempty"`
	Input        map[string]interface{} `json:"input,omitempty"`
}

// Anthropic error types

// AnthropicError represents an Anthropic API error
type AnthropicError struct {
	Type  string               `json:"type"`
	Error AnthropicErrorDetail `json:"error"`
}

// AnthropicErrorDetail represents the error details
type AnthropicErrorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// Conversion functions

// convertRequest converts a standard ChatRequest to Anthropic format
func (a *Adapter) convertRequest(req types.ChatRequest, stream bool) (*AnthropicRequest, error) {
	// Strip provider prefix from model name (e.g., "anthropic:claude-3-haiku" -> "claude-3-haiku")
	model := a.stripProviderPrefix(req.Model)

	anthropicReq := &AnthropicRequest{
		Model:       model,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      stream,
	}

	// Use default model if not specified
	if anthropicReq.Model == "" {
		anthropicReq.Model = DefaultModel
	}

	// Set default max tokens if not specified (required by Anthropic)
	if anthropicReq.MaxTokens == 0 {
		anthropicReq.MaxTokens = 4096
	}

	// Separate system message from other messages
	var systemMessage string
	var messages []types.Message

	for _, msg := range req.Messages {
		if msg.Role == types.RoleSystem {
			// Combine system messages
			for _, content := range msg.Content {
				if content.Type == types.ContentTypeText {
					if text, ok := content.Data.(string); ok {
						if systemMessage != "" {
							systemMessage += "\n\n"
						}
						systemMessage += text
					}
				}
			}
		} else {
			messages = append(messages, msg)
		}
	}

	if systemMessage != "" {
		anthropicReq.System = systemMessage
	}

	// Convert messages
	for _, msg := range messages {
		anthropicMsg, err := a.convertMessage(msg)
		if err != nil {
			return nil, err
		}
		anthropicReq.Messages = append(anthropicReq.Messages, anthropicMsg)
	}

	// Convert tools
	if len(req.Tools) > 0 {
		for _, tool := range req.Tools {
			anthropicTool := AnthropicTool{
				Name:        tool.Name,
				Description: tool.Description,
				InputSchema: tool.Schema,
			}
			anthropicReq.Tools = append(anthropicReq.Tools, anthropicTool)
		}
	}

	return anthropicReq, nil
}

// convertMessage converts a standard Message to Anthropic format
func (a *Adapter) convertMessage(msg types.Message) (AnthropicMessage, error) {
	anthropicMsg := AnthropicMessage{
		Role: string(msg.Role),
	}

	// Handle content
	for _, content := range msg.Content {
		switch content.Type {
		case types.ContentTypeText:
			if text, ok := content.Data.(string); ok {
				anthropicMsg.Content = append(anthropicMsg.Content, AnthropicContent{
					Type: "text",
					Text: text,
				})
			}
		case types.ContentTypeImage:
			if imageData, ok := content.Data.(map[string]interface{}); ok {
				// Handle different image formats
				if url, ok := imageData["url"].(string); ok {
					// For now, we'll note that Anthropic requires base64 encoded images
					// In a real implementation, you'd need to fetch and encode the image
					anthropicMsg.Content = append(anthropicMsg.Content, AnthropicContent{
						Type: "image",
						Source: &AnthropicImageSource{
							Type:      "base64",
							MediaType: "image/jpeg", // Default, should be detected
							Data:      url,          // This should be base64 data
						},
					})
				}
			}
		case types.ContentTypeToolResult:
			if toolResult, ok := content.Data.(map[string]interface{}); ok {
				if toolUseID, ok := toolResult["tool_use_id"].(string); ok {
					if resultContent, ok := toolResult["content"].(string); ok {
						anthropicMsg.Content = append(anthropicMsg.Content, AnthropicContent{
							Type:      "tool_result",
							ToolUseID: toolUseID,
							Content:   resultContent,
						})
					}
				}
			}
		}
	}

	// Handle tool calls - convert to tool_use content blocks
	if len(msg.ToolCalls) > 0 {
		for _, toolCall := range msg.ToolCalls {
			var input map[string]interface{}
			if err := json.Unmarshal(toolCall.Arguments, &input); err != nil {
				return AnthropicMessage{}, err
			}

			anthropicMsg.Content = append(anthropicMsg.Content, AnthropicContent{
				Type:      "tool_use",
				ToolUseID: toolCall.ID,
				Name:      toolCall.Name,
				Input:     input,
			})
		}
	}

	return anthropicMsg, nil
}

// convertResponse converts an Anthropic response to standard format
func (a *Adapter) convertResponse(resp AnthropicResponse, requestID string) (*types.ChatResponse, error) {
	// Convert message
	msg, err := a.convertAnthropicMessage(resp)
	if err != nil {
		return nil, err
	}

	// Calculate cost
	usage := types.TokenUsage{
		PromptTokens:     resp.Usage.InputTokens,
		CompletionTokens: resp.Usage.OutputTokens,
		Model:            resp.Model,
		Provider:         "anthropic",
	}
	costEstimate := a.Cost(usage)

	return &types.ChatResponse{
		ID:       resp.ID,
		Model:    resp.Model,
		Messages: []types.Message{msg},
		Usage: types.Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
		},
		Cost: types.Cost{
			USD:       costEstimate.TotalCost,
			Estimated: costEstimate.Estimated,
			Version:   costEstimate.PricingVersion,
		},
		Metadata: types.ResponseMetadata{
			RequestID:      requestID,
			Provider:       "anthropic",
			Model:          resp.Model,
			ProcessingTime: time.Duration(0), // Will be set by caller
		},
	}, nil
}

// convertAnthropicMessage converts an Anthropic message to standard format
func (a *Adapter) convertAnthropicMessage(resp AnthropicResponse) (types.Message, error) {
	stdMsg := types.Message{
		Role: types.MessageRole(resp.Role),
	}

	// Handle content blocks
	for _, content := range resp.Content {
		switch content.Type {
		case "text":
			stdMsg.Content = append(stdMsg.Content, types.Content{
				Type: types.ContentTypeText,
				Data: content.Text,
			})
		case "tool_use":
			// Convert tool use to tool call
			toolCall := types.ToolCall{
				ID:   content.ToolUseID,
				Name: content.Name,
			}

			// Convert input to JSON
			if content.Input != nil {
				inputJSON, err := json.Marshal(content.Input)
				if err != nil {
					return types.Message{}, err
				}
				toolCall.Arguments = json.RawMessage(inputJSON)
			}

			stdMsg.ToolCalls = append(stdMsg.ToolCalls, toolCall)
		}
	}

	return stdMsg, nil
}
