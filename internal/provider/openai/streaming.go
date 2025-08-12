package openai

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

// processStreamingResponse processes OpenAI's streaming response format
func (a *Adapter) processStreamingResponse(ctx context.Context, body io.Reader, writer streaming.StreamWriter) error {
	scanner := bufio.NewScanner(body)

	var totalUsage types.Usage
	var accumulatedContent strings.Builder
	var currentToolCalls = make(map[string]*types.ToolCall)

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

		// Check for stream end
		if data == "[DONE]" {
			break
		}

		// Parse JSON chunk
		var chunk OpenAIStreamResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return fmt.Errorf("failed to parse streaming chunk: %w", err)
		}

		// Process chunk
		if err := a.processStreamChunk(chunk, writer, &totalUsage, &accumulatedContent, currentToolCalls); err != nil {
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
		Model:            "", // Will be set from chunk
		Provider:         "openai",
	}
	costEstimate := a.Cost(usage)

	// Send done event
	return writer.WriteDone(totalUsage, types.Cost{
		USD:       costEstimate.TotalCost,
		Estimated: costEstimate.Estimated,
		Version:   costEstimate.PricingVersion,
	})
}

// processStreamChunk processes a single streaming chunk
func (a *Adapter) processStreamChunk(
	chunk OpenAIStreamResponse,
	writer streaming.StreamWriter,
	totalUsage *types.Usage,
	accumulatedContent *strings.Builder,
	currentToolCalls map[string]*types.ToolCall,
) error {
	if len(chunk.Choices) == 0 {
		return nil
	}

	choice := chunk.Choices[0]
	delta := choice.Delta

	if delta == nil {
		return nil
	}

	// Handle content delta
	if content, ok := delta.Content.(string); ok && content != "" {
		accumulatedContent.WriteString(content)
		if err := writer.WriteToken(content); err != nil {
			return err
		}
	}

	// Handle tool call deltas
	if len(delta.ToolCalls) > 0 {
		for _, toolCallDelta := range delta.ToolCalls {
			if err := a.processToolCallDelta(toolCallDelta, writer, currentToolCalls); err != nil {
				return err
			}
		}
	}

	// Handle finish reason
	if choice.FinishReason != "" {
		switch choice.FinishReason {
		case "tool_calls":
			// Tool calls are complete, send tool call events
			for _, toolCall := range currentToolCalls {
				// Parse arguments
				var args map[string]interface{}
				if err := json.Unmarshal([]byte(toolCall.Arguments), &args); err != nil {
					return fmt.Errorf("failed to parse tool call arguments: %w", err)
				}

				if err := writer.WriteToolCall(toolCall.ID, toolCall.Name, args); err != nil {
					return err
				}
			}
		case "length":
			// Token limit reached
			if err := writer.WriteError("token_limit_reached", "Response truncated due to token limit", 0); err != nil {
				return err
			}
		case "content_filter":
			// Content filtered
			if err := writer.WriteError("content_filtered", "Response filtered due to content policy", 0); err != nil {
				return err
			}
		}
	}

	return nil
}

// processToolCallDelta processes a tool call delta from streaming
func (a *Adapter) processToolCallDelta(
	toolCallDelta OpenAIToolCall,
	writer streaming.StreamWriter,
	currentToolCalls map[string]*types.ToolCall,
) error {
	// Get or create tool call
	toolCall, exists := currentToolCalls[toolCallDelta.ID]
	if !exists {
		toolCall = &types.ToolCall{
			ID:   toolCallDelta.ID,
			Name: toolCallDelta.Function.Name,
		}
		currentToolCalls[toolCallDelta.ID] = toolCall
	}

	// Accumulate function name
	if toolCallDelta.Function.Name != "" {
		toolCall.Name = toolCallDelta.Function.Name
	}

	// Accumulate function arguments
	if toolCallDelta.Function.Arguments != "" {
		toolCall.Arguments = append(toolCall.Arguments, []byte(toolCallDelta.Function.Arguments)...)
	}

	return nil
}

// StreamingParser handles OpenAI streaming format parsing with enhanced safety
type StreamingParser struct {
	onChunk func(OpenAIStreamResponse) error
	onError func(error)
}

// NewStreamingParser creates a new OpenAI streaming parser
func NewStreamingParser(onChunk func(OpenAIStreamResponse) error, onError func(error)) *StreamingParser {
	return &StreamingParser{
		onChunk: onChunk,
		onError: onError,
	}
}

// ParseStream parses an OpenAI streaming response with comprehensive error handling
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

		// Check for stream end
		if data == "[DONE]" {
			break
		}

		// Validate JSON size before parsing
		if len(data) > 1024*1024 { // 1MB limit
			if p.onError != nil {
				p.onError(fmt.Errorf("chunk too large: %d bytes", len(data)))
			}
			continue
		}

		// Parse JSON chunk with safety
		var chunk OpenAIStreamResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			if p.onError != nil {
				p.onError(fmt.Errorf("failed to parse chunk: %w", err))
			}
			continue
		}

		// Process chunk
		if p.onChunk != nil {
			if err := p.onChunk(chunk); err != nil {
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

// SSELineParser handles Server-Sent Events line parsing
type SSELineParser struct {
	eventType string
	data      strings.Builder
	onEvent   func(eventType, data string) error
}

// NewSSELineParser creates a new SSE line parser
func NewSSELineParser(onEvent func(eventType, data string) error) *SSELineParser {
	return &SSELineParser{
		onEvent: onEvent,
	}
}

// ParseLine parses a single SSE line
func (p *SSELineParser) ParseLine(line string) error {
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
func (p *SSELineParser) Reset() {
	p.eventType = ""
	p.data.Reset()
}
