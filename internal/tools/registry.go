package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/example/go-ai-sdk/internal/types"
)

// Registry manages tool registration and execution
type Registry struct {
	tools map[string]Tool
	mutex sync.RWMutex
}

// NewRegistry creates a new tool registry
func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

// Register adds a tool to the registry
func (r *Registry) Register(tool Tool) error {
	if tool == nil {
		return fmt.Errorf("tool cannot be nil")
	}

	name := tool.Name()
	if name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("tool with name %q already registered", name)
	}

	r.tools[name] = tool
	return nil
}

// Unregister removes a tool from the registry
func (r *Registry) Unregister(name string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if _, exists := r.tools[name]; !exists {
		return fmt.Errorf("tool with name %q not found", name)
	}

	delete(r.tools, name)
	return nil
}

// Get retrieves a tool by name
func (r *Registry) Get(name string) (Tool, bool) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	tool, exists := r.tools[name]
	return tool, exists
}

// List returns all registered tool names
func (r *Registry) List() []string {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	return names
}

// GetDefinitions returns tool definitions for API requests
func (r *Registry) GetDefinitions() []types.ToolDefinition {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	definitions := make([]types.ToolDefinition, 0, len(r.tools))
	for _, tool := range r.tools {
		schema := tool.Schema()
		schemaMap := make(map[string]interface{})

		// Convert schema to map for JSON serialization
		if schema != nil {
			schemaBytes, err := json.Marshal(schema)
			if err == nil {
				json.Unmarshal(schemaBytes, &schemaMap)
			}
		}

		definitions = append(definitions, types.ToolDefinition{
			Name:        tool.Name(),
			Description: tool.Description(),
			Schema:      schemaMap,
		})
	}
	return definitions
}

// Execute runs a tool with the given arguments
func (r *Registry) Execute(ctx context.Context, name string, args json.RawMessage) (interface{}, error) {
	tool, exists := r.Get(name)
	if !exists {
		return nil, &ToolError{
			Code:    "tool_not_found",
			Message: fmt.Sprintf("tool %q not found", name),
		}
	}

	return tool.Execute(ctx, args)
}

// ExecuteToolCalls processes a list of tool calls sequentially
func (r *Registry) ExecuteToolCalls(ctx context.Context, toolCalls []types.ToolCall) ([]ToolCallResult, error) {
	if len(toolCalls) > 8 {
		return nil, &ToolError{
			Code:    "too_many_tools",
			Message: fmt.Sprintf("maximum 8 tools per turn allowed, got %d", len(toolCalls)),
		}
	}

	results := make([]ToolCallResult, len(toolCalls))

	// Execute tools sequentially (parallel execution deferred to v1.1)
	for i, toolCall := range toolCalls {
		result, err := r.Execute(ctx, toolCall.Name, toolCall.Arguments)

		results[i] = ToolCallResult{
			ID:     toolCall.ID,
			Name:   toolCall.Name,
			Result: result,
			Error:  err,
		}

		// If context is cancelled, stop execution
		if ctx.Err() != nil {
			return results[:i+1], ctx.Err()
		}
	}

	return results, nil
}

// ToolCallResult represents the result of executing a tool call
type ToolCallResult struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Result interface{} `json:"result,omitempty"`
	Error  error       `json:"error,omitempty"`
}

// ToToolResultEvent converts a ToolCallResult to a stream event
func (r ToolCallResult) ToToolResultEvent() types.ToolResultEvent {
	return types.ToolResultEvent{
		ID:     r.ID,
		Result: r.Result,
	}
}

// HasError returns true if the result contains an error
func (r ToolCallResult) HasError() bool {
	return r.Error != nil
}

// GetErrorCode returns the error code if the result has an error
func (r ToolCallResult) GetErrorCode() string {
	if r.Error == nil {
		return ""
	}
	if toolErr, ok := r.Error.(*ToolError); ok {
		return toolErr.Code
	}
	return "unknown_error"
}
