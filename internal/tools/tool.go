package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/invopop/jsonschema"
)

// Tool represents a tool that can be called by the AI
type Tool interface {
	// Name returns the unique name of the tool
	Name() string

	// Description returns a human-readable description of what the tool does
	Description() string

	// Schema returns the JSON schema for the tool's arguments
	Schema() *jsonschema.Schema

	// Execute runs the tool with the provided arguments
	Execute(ctx context.Context, args json.RawMessage) (interface{}, error)
}

// ToolFunc is a convenience type for creating tools from functions
type ToolFunc[T any] struct {
	name        string
	description string
	schema      *jsonschema.Schema
	handler     func(ctx context.Context, args T) (interface{}, error)
}

// NewToolFunc creates a new tool from a function with typed arguments
func NewToolFunc[T any](name, description string, handler func(ctx context.Context, args T) (interface{}, error)) (*ToolFunc[T], error) {
	if name == "" {
		return nil, fmt.Errorf("tool name cannot be empty")
	}
	if handler == nil {
		return nil, fmt.Errorf("tool handler cannot be nil")
	}

	// Generate JSON schema from the type T
	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties:  false,
		RequiredFromJSONSchemaTags: true,
	}

	var zero T
	schema := reflector.Reflect(zero)

	return &ToolFunc[T]{
		name:        name,
		description: description,
		schema:      schema,
		handler:     handler,
	}, nil
}

// Name returns the tool name
func (t *ToolFunc[T]) Name() string {
	return t.name
}

// Description returns the tool description
func (t *ToolFunc[T]) Description() string {
	return t.description
}

// Schema returns the JSON schema for arguments
func (t *ToolFunc[T]) Schema() *jsonschema.Schema {
	return t.schema
}

// Execute runs the tool with the provided arguments
func (t *ToolFunc[T]) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
	// Check argument size limit (64KB)
	if len(args) > 64*1024 {
		return nil, &ToolError{
			Code:    "args_too_large",
			Message: fmt.Sprintf("tool arguments exceed 64KB limit: %d bytes", len(args)),
		}
	}

	var typedArgs T
	if err := json.Unmarshal(args, &typedArgs); err != nil {
		return nil, &ToolError{
			Code:    "invalid_args",
			Message: fmt.Sprintf("failed to decode tool arguments: %v", err),
		}
	}

	result, err := t.handler(ctx, typedArgs)
	if err != nil {
		return nil, err
	}

	// Check result size limit (64KB)
	resultBytes, err := json.Marshal(result)
	if err != nil {
		return nil, &ToolError{
			Code:    "result_marshal_error",
			Message: fmt.Sprintf("failed to marshal tool result: %v", err),
		}
	}

	if len(resultBytes) > 64*1024 {
		return nil, &ToolError{
			Code:    "result_too_large",
			Message: fmt.Sprintf("tool result exceeds 64KB limit: %d bytes", len(resultBytes)),
		}
	}

	return result, nil
}

// ToolError represents an error that occurred during tool execution
type ToolError struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Error implements the error interface
func (e *ToolError) Error() string {
	return fmt.Sprintf("tool error [%s]: %s", e.Code, e.Message)
}

// Is implements error comparison for Go 1.13+ error handling
func (e *ToolError) Is(target error) bool {
	if t, ok := target.(*ToolError); ok {
		return e.Code == t.Code
	}
	return false
}

// Common tool error codes
var (
	ErrArgsTooBig      = &ToolError{Code: "args_too_large"}
	ErrResultTooBig    = &ToolError{Code: "result_too_large"}
	ErrInvalidArgs     = &ToolError{Code: "invalid_args"}
	ErrExecutionFailed = &ToolError{Code: "execution_failed"}
)
