package openai

import (
	"encoding/json"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// OpenAI API request/response types

// OpenAIChatRequest represents an OpenAI chat completion request
type OpenAIChatRequest struct {
	Model          string                `json:"model"`
	Messages       []OpenAIMessage       `json:"messages"`
	MaxTokens      int                   `json:"max_tokens,omitempty"`
	Temperature    float64               `json:"temperature,omitempty"`
	TopP           float64               `json:"top_p,omitempty"`
	Stream         bool                  `json:"stream,omitempty"`
	Tools          []OpenAITool          `json:"tools,omitempty"`
	ToolChoice     interface{}           `json:"tool_choice,omitempty"`
	ResponseFormat *OpenAIResponseFormat `json:"response_format,omitempty"`
	Stop           []string              `json:"stop,omitempty"`
	User           string                `json:"user,omitempty"`
}

// OpenAIMessage represents a message in OpenAI format
type OpenAIMessage struct {
	Role       string           `json:"role"`
	Content    interface{}      `json:"content,omitempty"` // Can be string or []OpenAIContent
	Name       string           `json:"name,omitempty"`
	ToolCalls  []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

// OpenAIContent represents content within a message
type OpenAIContent struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *OpenAIImageURL `json:"image_url,omitempty"`
}

// OpenAIImageURL represents an image URL in OpenAI format
type OpenAIImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

// OpenAITool represents a tool definition in OpenAI format
type OpenAITool struct {
	Type     string            `json:"type"`
	Function OpenAIFunctionDef `json:"function"`
}

// OpenAIFunctionDef represents a function definition
type OpenAIFunctionDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// OpenAIToolCall represents a tool call in OpenAI format
type OpenAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function OpenAIFunctionCall `json:"function"`
}

// OpenAIFunctionCall represents a function call
type OpenAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// OpenAIResponseFormat represents the response format specification
type OpenAIResponseFormat struct {
	Type string `json:"type"`
}

// OpenAI API response types

// OpenAIChatResponse represents an OpenAI chat completion response
type OpenAIChatResponse struct {
	ID                string         `json:"id"`
	Object            string         `json:"object"`
	Created           int64          `json:"created"`
	Model             string         `json:"model"`
	Choices           []OpenAIChoice `json:"choices"`
	Usage             OpenAIUsage    `json:"usage"`
	SystemFingerprint string         `json:"system_fingerprint,omitempty"`
}

// OpenAIChoice represents a choice in the response
type OpenAIChoice struct {
	Index        int            `json:"index"`
	Message      OpenAIMessage  `json:"message,omitempty"`
	Delta        *OpenAIMessage `json:"delta,omitempty"`
	FinishReason string         `json:"finish_reason,omitempty"`
}

// OpenAIUsage represents token usage information
type OpenAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// OpenAI streaming response types

// OpenAIStreamResponse represents a streaming response chunk
type OpenAIStreamResponse struct {
	ID                string         `json:"id"`
	Object            string         `json:"object"`
	Created           int64          `json:"created"`
	Model             string         `json:"model"`
	Choices           []OpenAIChoice `json:"choices"`
	SystemFingerprint string         `json:"system_fingerprint,omitempty"`
}

// OpenAI error types

// OpenAIError represents an OpenAI API error
type OpenAIError struct {
	Error OpenAIErrorDetail `json:"error"`
}

// OpenAIErrorDetail represents the error details
type OpenAIErrorDetail struct {
	Message string      `json:"message"`
	Type    string      `json:"type"`
	Param   string      `json:"param,omitempty"`
	Code    interface{} `json:"code,omitempty"`
}

// Conversion functions

// convertRequest converts a standard ChatRequest to OpenAI format
func (a *Adapter) convertRequest(req types.ChatRequest, stream bool) (*OpenAIChatRequest, error) {
	// Strip provider prefix from model name (e.g., "openai:gpt-4o-mini" -> "gpt-4o-mini")
	model := a.stripProviderPrefix(req.Model)

	openaiReq := &OpenAIChatRequest{
		Model:       model,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      stream,
	}

	// Use default model if not specified
	if openaiReq.Model == "" {
		openaiReq.Model = DefaultModel
	}

	// Convert messages
	for _, msg := range req.Messages {
		openaiMsg, err := a.convertMessage(msg)
		if err != nil {
			return nil, err
		}
		openaiReq.Messages = append(openaiReq.Messages, openaiMsg)
	}

	// Convert tools
	if len(req.Tools) > 0 {
		for _, tool := range req.Tools {
			openaiTool := OpenAITool{
				Type: "function",
				Function: OpenAIFunctionDef{
					Name:        tool.Name,
					Description: tool.Description,
					Parameters:  tool.Schema,
				},
			}
			openaiReq.Tools = append(openaiReq.Tools, openaiTool)
		}
		openaiReq.ToolChoice = "auto"
	}

	// Handle JSON mode
	if req.JSONMode {
		openaiReq.ResponseFormat = &OpenAIResponseFormat{
			Type: "json_object",
		}
	}

	// Handle structured response format
	if req.ResponseFormat != nil {
		if formatType, ok := req.ResponseFormat["type"].(string); ok {
			openaiReq.ResponseFormat = &OpenAIResponseFormat{
				Type: formatType,
			}
		}
	}

	return openaiReq, nil
}

// convertMessage converts a standard Message to OpenAI format
func (a *Adapter) convertMessage(msg types.Message) (OpenAIMessage, error) {
	openaiMsg := OpenAIMessage{
		Role: string(msg.Role),
	}

	// Handle content
	if len(msg.Content) == 1 && msg.Content[0].Type == types.ContentTypeText {
		// Simple text content
		if text, ok := msg.Content[0].Data.(string); ok {
			openaiMsg.Content = text
		}
	} else if len(msg.Content) > 1 || (len(msg.Content) == 1 && msg.Content[0].Type != types.ContentTypeText) {
		// Multi-modal content
		var openaiContent []OpenAIContent
		for _, content := range msg.Content {
			switch content.Type {
			case types.ContentTypeText:
				if text, ok := content.Data.(string); ok {
					openaiContent = append(openaiContent, OpenAIContent{
						Type: "text",
						Text: text,
					})
				}
			case types.ContentTypeImage:
				if imageData, ok := content.Data.(map[string]interface{}); ok {
					if url, ok := imageData["url"].(string); ok {
						detail := "auto"
						if d, ok := imageData["detail"].(string); ok {
							detail = d
						}
						openaiContent = append(openaiContent, OpenAIContent{
							Type: "image_url",
							ImageURL: &OpenAIImageURL{
								URL:    url,
								Detail: detail,
							},
						})
					}
				}
			}
		}
		openaiMsg.Content = openaiContent
	}

	// Handle tool calls
	if len(msg.ToolCalls) > 0 {
		for _, toolCall := range msg.ToolCalls {
			openaiToolCall := OpenAIToolCall{
				ID:   toolCall.ID,
				Type: "function",
				Function: OpenAIFunctionCall{
					Name:      toolCall.Name,
					Arguments: string(toolCall.Arguments),
				},
			}
			openaiMsg.ToolCalls = append(openaiMsg.ToolCalls, openaiToolCall)
		}
	}

	// Handle tool call ID for tool role messages
	if msg.Role == types.RoleTool && len(msg.ToolCalls) > 0 {
		openaiMsg.ToolCallID = msg.ToolCalls[0].ID
	}

	return openaiMsg, nil
}

// convertResponse converts an OpenAI response to standard format
func (a *Adapter) convertResponse(resp OpenAIChatResponse, requestID string) (*types.ChatResponse, error) {
	if len(resp.Choices) == 0 {
		return nil, types.NewAPIError(types.ErrProviderUnavailable, "no choices in response")
	}

	choice := resp.Choices[0]

	// Convert message
	msg, err := a.convertOpenAIMessage(choice.Message)
	if err != nil {
		return nil, err
	}

	// Calculate cost
	usage := types.TokenUsage{
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		Model:            resp.Model,
		Provider:         "openai",
	}
	costEstimate := a.Cost(usage)

	return &types.ChatResponse{
		ID:       resp.ID,
		Model:    resp.Model,
		Messages: []types.Message{msg},
		Usage: types.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
		Cost: types.Cost{
			USD:       costEstimate.TotalCost,
			Estimated: costEstimate.Estimated,
			Version:   costEstimate.PricingVersion,
		},
		Metadata: types.ResponseMetadata{
			RequestID:      requestID,
			Provider:       "openai",
			Model:          resp.Model,
			ProcessingTime: time.Duration(0), // Will be set by caller
		},
	}, nil
}

// convertOpenAIMessage converts an OpenAI message to standard format
func (a *Adapter) convertOpenAIMessage(msg OpenAIMessage) (types.Message, error) {
	stdMsg := types.Message{
		Role: types.MessageRole(msg.Role),
	}

	// Handle content
	switch content := msg.Content.(type) {
	case string:
		// Simple text content
		stdMsg.Content = []types.Content{{
			Type: types.ContentTypeText,
			Data: content,
		}}
	case []interface{}:
		// Multi-modal content
		for _, item := range content {
			if contentMap, ok := item.(map[string]interface{}); ok {
				if contentType, ok := contentMap["type"].(string); ok {
					switch contentType {
					case "text":
						if text, ok := contentMap["text"].(string); ok {
							stdMsg.Content = append(stdMsg.Content, types.Content{
								Type: types.ContentTypeText,
								Data: text,
							})
						}
					case "image_url":
						if imageURL, ok := contentMap["image_url"].(map[string]interface{}); ok {
							stdMsg.Content = append(stdMsg.Content, types.Content{
								Type: types.ContentTypeImage,
								Data: imageURL,
							})
						}
					}
				}
			}
		}
	}

	// Handle tool calls
	if len(msg.ToolCalls) > 0 {
		for _, toolCall := range msg.ToolCalls {
			stdToolCall := types.ToolCall{
				ID:        toolCall.ID,
				Name:      toolCall.Function.Name,
				Arguments: json.RawMessage(toolCall.Function.Arguments),
			}
			stdMsg.ToolCalls = append(stdMsg.ToolCalls, stdToolCall)
		}
	}

	return stdMsg, nil
}
