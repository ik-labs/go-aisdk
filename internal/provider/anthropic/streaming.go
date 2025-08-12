package anthropic

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

// processStreamingResponse processes Anthropic's streaming response format
func (a *Adapter) processStreamingResponse(ctx context.Context, body io.Reader, writer streaming.StreamWriter) error {
	scanner := bufio.NewScanner(body)

	var totalUsage types.Usage
	var accumulatedContent strings.Builder
	var currentToolUses = make(map[string]*types.ToolCall)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Text()

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		// Parse SSE format: "data: {json}"
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// Parse JSON chunk
		var event AnthropicStreamEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return fmt.Errorf("failed to parse streaming chunk: %w", err)
		}

		// Process event
		if err := a.processStreamEvent(event, writer, &totalUsage, &accumulatedContent, currentToolUses); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading stream: %w", err)
	}

	// Calculate final cost
	usage := types.TokenUsage{
		PromptTokens:     totalUsage.PromptTokens,
		CompletionTokens: totalUsage.CompletionTokens,
		Model:            "", // Will be set from event
		Provider:         "anthropic",
	}
	costEstimate := a.Cost(usage)

	// Send done event
	return writer.WriteDone(totalUsage, types.Cost{
		USD:       costEstimate.TotalCost,
		Estimated: costEstimate.Estimated,
		Version:   costEstimate.PricingVersion,
	})
}

// processStreamEvent processes a single streaming event
func (a *Adapter) processStreamEvent(
	event AnthropicStreamEvent,
	writer streaming.StreamWriter,
	totalUsage *types.Usage,
	accumulatedContent *strings.Builder,
	currentToolUses map[string]*types.ToolCall,
) error {
	switch event.Type {
	case "message_start":
		// Message started - extract initial metadata
		if event.Message != nil {
			totalUsage.PromptTokens = event.Message.Usage.InputTokens
		}

	case "content_block_start":
		// Content block started - could be text or tool_use
		if event.ContentBlock != nil {
			switch event.ContentBlock.Type {
			case "tool_use":
				// Start of a tool use block
				toolCall := &types.ToolCall{
					ID:   event.ContentBlock.ToolUseID,
					Name: event.ContentBlock.Name,
				}
				currentToolUses[event.ContentBlock.ToolUseID] = toolCall
			}
		}

	case "content_block_delta":
		// Content delta - could be text or tool input
		if event.Delta != nil {
			if deltaMap, ok := event.Delta.(map[string]interface{}); ok {
				deltaType, _ := deltaMap["type"].(string)

				switch deltaType {
				case "text_delta":
					if text, ok := deltaMap["text"].(string); ok {
						accumulatedContent.WriteString(text)
						if err := writer.WriteToken(text); err != nil {
							return err
						}
					}
				case "input_json_delta":
					if partialJSON, ok := deltaMap["partial_json"].(string); ok {
						// Accumulate tool input JSON
						// Find the tool use this delta belongs to
						for _, toolCall := range currentToolUses {
							toolCall.Arguments = append(toolCall.Arguments, []byte(partialJSON)...)
						}
					}
				}
			}
		}

	case "content_block_stop":
		// Content block completed
		if event.Index >= 0 {
			// Check if this was a tool use block
			for toolUseID, toolCall := range currentToolUses {
				// Parse the complete arguments
				var args map[string]interface{}
				if len(toolCall.Arguments) > 0 {
					if err := json.Unmarshal(toolCall.Arguments, &args); err != nil {
						return fmt.Errorf("failed to parse tool call arguments: %w", err)
					}
				}

				// Send tool call event
				if err := writer.WriteToolCall(toolCall.ID, toolCall.Name, args); err != nil {
					return err
				}

				// Remove from current tool uses
				delete(currentToolUses, toolUseID)
			}
		}

	case "message_delta":
		// Message delta - usually contains stop reason
		if event.Delta != nil {
			if deltaMap, ok := event.Delta.(map[string]interface{}); ok {
				if stopReason, ok := deltaMap["stop_reason"].(string); ok {
					switch stopReason {
					case "max_tokens":
						if err := writer.WriteError("token_limit_reached", "Response truncated due to token limit", 0); err != nil {
							return err
						}
					case "stop_sequence":
						// Normal completion with stop sequence
					case "tool_use":
						// Completed with tool use - tools already sent above
					}
				}
			}
		}

	case "message_stop":
		// Message completed - extract final usage
		if event.Usage != nil {
			totalUsage.CompletionTokens = event.Usage.OutputTokens
			totalUsage.TotalTokens = totalUsage.PromptTokens + totalUsage.CompletionTokens
		}

	case "error":
		// Error event
		if event.Delta != nil {
			if deltaMap, ok := event.Delta.(map[string]interface{}); ok {
				if message, ok := deltaMap["message"].(string); ok {
					if err := writer.WriteError("provider_error", message, 0); err != nil {
						return err
					}
				}
			}
		}
	}

	return nil
}

// StreamingParser handles Anthropic streaming format parsing
type StreamingParser struct {
	onEvent func(AnthropicStreamEvent) error
	onError func(error)
}

// NewStreamingParser creates a new Anthropic streaming parser
func NewStreamingParser(onEvent func(AnthropicStreamEvent) error, onError func(error)) *StreamingParser {
	return &StreamingParser{
		onEvent: onEvent,
		onError: onError,
	}
}

// ParseStream parses an Anthropic streaming response
func (p *StreamingParser) ParseStream(ctx context.Context, reader io.Reader) error {
	scanner := bufio.NewScanner(reader)

	// Set a reasonable buffer size limit to prevent memory issues
	const maxScanTokenSize = 1024 * 1024 // 1MB
	buf := make([]byte, maxScanTokenSize)
	scanner.Buffer(buf, maxScanTokenSize)

	lineCount := 0
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		lineCount++
		// Prevent infinite loops with malformed streams
		if lineCount > 10000 {
			return fmt.Errorf("stream too long: exceeded 10000 lines")
		}

		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		// Parse SSE format
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// Validate JSON size before parsing
		if len(data) > 1024*1024 { // 1MB limit
			if p.onError != nil {
				p.onError(fmt.Errorf("chunk too large: %d bytes", len(data)))
			}
			continue
		}

		// Parse JSON event
		var event AnthropicStreamEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			if p.onError != nil {
				p.onError(fmt.Errorf("failed to parse event: %w", err))
			}
			continue
		}

		// Process event
		if p.onEvent != nil {
			if err := p.onEvent(event); err != nil {
				if p.onError != nil {
					p.onError(err)
				}
				return err
			}
		}
	}

	if err := scanner.Err(); err != nil {
		if p.onError != nil {
			p.onError(fmt.Errorf("scanner error: %w", err))
		}
		return err
	}

	return nil
}

// AnthropicSSEParser handles Anthropic-specific SSE parsing
type AnthropicSSEParser struct {
	eventType string
	data      strings.Builder
	onEvent   func(eventType, data string) error
}

// NewAnthropicSSEParser creates a new Anthropic SSE parser
func NewAnthropicSSEParser(onEvent func(eventType, data string) error) *AnthropicSSEParser {
	return &AnthropicSSEParser{
		onEvent: onEvent,
	}
}

// ParseLine parses a single SSE line
func (p *AnthropicSSEParser) ParseLine(line string) error {
	line = strings.TrimSpace(line)

	// Empty line indicates end of event
	if line == "" {
		if p.data.Len() > 0 {
			if p.onEvent != nil {
				if err := p.onEvent(p.eventType, p.data.String()); err != nil {
					return err
				}
			}
			// Reset for next event
			p.eventType = ""
			p.data.Reset()
		}
		return nil
	}

	// Skip comments
	if strings.HasPrefix(line, ":") {
		return nil
	}

	// Parse field
	colonIndex := strings.Index(line, ":")
	if colonIndex == -1 {
		// Field with no value
		return nil
	}

	field := line[:colonIndex]
	value := strings.TrimSpace(line[colonIndex+1:])

	switch field {
	case "event":
		p.eventType = value
	case "data":
		if p.data.Len() > 0 {
			p.data.WriteString("\n")
		}
		p.data.WriteString(value)
	case "id", "retry":
		// Ignore for now
	}

	return nil
}

// Reset resets the parser state
func (p *AnthropicSSEParser) Reset() {
	p.eventType = ""
	p.data.Reset()
}

// ToolCallAccumulator helps accumulate tool call data across streaming events
type ToolCallAccumulator struct {
	toolCalls map[string]*AccumulatedToolCall
}

// AccumulatedToolCall represents a tool call being built from streaming events
type AccumulatedToolCall struct {
	ID        string
	Name      string
	Arguments []byte
	Complete  bool
}

// NewToolCallAccumulator creates a new tool call accumulator
func NewToolCallAccumulator() *ToolCallAccumulator {
	return &ToolCallAccumulator{
		toolCalls: make(map[string]*AccumulatedToolCall),
	}
}

// AddToolUse starts accumulating a new tool use
func (t *ToolCallAccumulator) AddToolUse(id, name string) {
	t.toolCalls[id] = &AccumulatedToolCall{
		ID:        id,
		Name:      name,
		Arguments: make([]byte, 0),
		Complete:  false,
	}
}

// AddInputDelta adds input JSON delta to a tool call
func (t *ToolCallAccumulator) AddInputDelta(id, partialJSON string) {
	if toolCall, exists := t.toolCalls[id]; exists {
		toolCall.Arguments = append(toolCall.Arguments, []byte(partialJSON)...)
	}
}

// CompleteToolCall marks a tool call as complete and returns it
func (t *ToolCallAccumulator) CompleteToolCall(id string) (*types.ToolCall, error) {
	accumulated, exists := t.toolCalls[id]
	if !exists {
		return nil, fmt.Errorf("tool call %s not found", id)
	}

	accumulated.Complete = true

	// Parse the complete arguments
	var args map[string]interface{}
	if len(accumulated.Arguments) > 0 {
		if err := json.Unmarshal(accumulated.Arguments, &args); err != nil {
			return nil, fmt.Errorf("failed to parse tool call arguments: %w", err)
		}
	}

	toolCall := &types.ToolCall{
		ID:        accumulated.ID,
		Name:      accumulated.Name,
		Arguments: json.RawMessage(accumulated.Arguments),
	}

	// Remove from accumulator
	delete(t.toolCalls, id)

	return toolCall, nil
}

// GetPendingToolCalls returns all pending (incomplete) tool calls
func (t *ToolCallAccumulator) GetPendingToolCalls() map[string]*AccumulatedToolCall {
	pending := make(map[string]*AccumulatedToolCall)
	for id, toolCall := range t.toolCalls {
		if !toolCall.Complete {
			pending[id] = toolCall
		}
	}
	return pending
}

// Clear clears all accumulated tool calls
func (t *ToolCallAccumulator) Clear() {
	t.toolCalls = make(map[string]*AccumulatedToolCall)
}
