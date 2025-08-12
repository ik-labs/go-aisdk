package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewRegistry(t *testing.T) {
	registry := NewRegistry()
	assert.NotNil(t, registry)
	assert.Empty(t, registry.List())
}

func TestRegistry_Register(t *testing.T) {
	registry := NewRegistry()

	// Create test tools
	tool1, err := NewToolFunc("search", "Search tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return "result", nil
	})
	require.NoError(t, err)

	tool2, err := NewToolFunc("calculate", "Calculate tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return 42, nil
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		tool    Tool
		wantErr bool
		errMsg  string
	}{
		{
			name:    "register valid tool",
			tool:    tool1,
			wantErr: false,
		},
		{
			name:    "register another tool",
			tool:    tool2,
			wantErr: false,
		},
		{
			name:    "register duplicate tool",
			tool:    tool1,
			wantErr: true,
			errMsg:  "already registered",
		},
		{
			name:    "register nil tool",
			tool:    nil,
			wantErr: true,
			errMsg:  "tool cannot be nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := registry.Register(tt.tool)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}

	// Verify tools are registered
	names := registry.List()
	assert.Len(t, names, 2)
	assert.Contains(t, names, "search")
	assert.Contains(t, names, "calculate")
}

func TestRegistry_Get(t *testing.T) {
	registry := NewRegistry()

	tool, err := NewToolFunc("test", "Test tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return "result", nil
	})
	require.NoError(t, err)

	// Tool not found
	foundTool, exists := registry.Get("nonexistent")
	assert.False(t, exists)
	assert.Nil(t, foundTool)

	// Register and find tool
	err = registry.Register(tool)
	require.NoError(t, err)

	foundTool, exists = registry.Get("test")
	assert.True(t, exists)
	assert.Equal(t, tool, foundTool)
}

func TestRegistry_Unregister(t *testing.T) {
	registry := NewRegistry()

	tool, err := NewToolFunc("test", "Test tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return "result", nil
	})
	require.NoError(t, err)

	// Unregister non-existent tool
	err = registry.Unregister("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	// Register and unregister tool
	err = registry.Register(tool)
	require.NoError(t, err)

	err = registry.Unregister("test")
	assert.NoError(t, err)

	// Verify tool is gone
	_, exists := registry.Get("test")
	assert.False(t, exists)
}

func TestRegistry_GetDefinitions(t *testing.T) {
	registry := NewRegistry()

	tool1, err := NewToolFunc("search", "Search for information", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return nil, nil
	})
	require.NoError(t, err)

	tool2, err := NewToolFunc("calculate", "Perform calculations", func(ctx context.Context, args ComplexArgs) (interface{}, error) {
		return nil, nil
	})
	require.NoError(t, err)

	err = registry.Register(tool1)
	require.NoError(t, err)
	err = registry.Register(tool2)
	require.NoError(t, err)

	definitions := registry.GetDefinitions()
	assert.Len(t, definitions, 2)

	// Find search tool definition
	var searchDef *types.ToolDefinition
	for i, def := range definitions {
		if def.Name == "search" {
			searchDef = &definitions[i]
			break
		}
	}
	require.NotNil(t, searchDef)
	assert.Equal(t, "search", searchDef.Name)
	assert.Equal(t, "Search for information", searchDef.Description)
	assert.NotEmpty(t, searchDef.Schema)

	// Verify schema structure - check for $defs structure
	if defs, ok := searchDef.Schema["$defs"].(map[string]interface{}); ok {
		// Schema uses $ref structure
		simpleArgsDef, ok := defs["SimpleArgs"].(map[string]interface{})
		require.True(t, ok)
		properties, ok := simpleArgsDef["properties"].(map[string]interface{})
		require.True(t, ok)
		assert.Contains(t, properties, "query")
		assert.Contains(t, properties, "limit")
	} else {
		// Schema is inline
		properties, ok := searchDef.Schema["properties"].(map[string]interface{})
		require.True(t, ok)
		assert.Contains(t, properties, "query")
		assert.Contains(t, properties, "limit")
	}
}

func TestRegistry_Execute(t *testing.T) {
	registry := NewRegistry()

	tool, err := NewToolFunc("echo", "Echo tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return map[string]interface{}{
			"query": args.Query,
			"limit": args.Limit,
		}, nil
	})
	require.NoError(t, err)

	err = registry.Register(tool)
	require.NoError(t, err)

	tests := []struct {
		name     string
		toolName string
		args     json.RawMessage
		want     interface{}
		wantErr  bool
		errCode  string
	}{
		{
			name:     "execute existing tool",
			toolName: "echo",
			args:     json.RawMessage(`{"query": "test", "limit": 5}`),
			want: map[string]interface{}{
				"query": "test",
				"limit": 5,
			},
			wantErr: false,
		},
		{
			name:     "execute non-existent tool",
			toolName: "nonexistent",
			args:     json.RawMessage(`{}`),
			wantErr:  true,
			errCode:  "tool_not_found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := registry.Execute(context.Background(), tt.toolName, tt.args)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.errCode != "" {
					var toolErr *ToolError
					assert.ErrorAs(t, err, &toolErr)
					assert.Equal(t, tt.errCode, toolErr.Code)
				}
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.want, result)
			}
		})
	}
}

func TestRegistry_ExecuteToolCalls(t *testing.T) {
	registry := NewRegistry()

	// Register test tools
	echoTool, err := NewToolFunc("echo", "Echo tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return map[string]interface{}{"echo": args.Query}, nil
	})
	require.NoError(t, err)

	mathTool, err := NewToolFunc("add", "Add numbers", func(ctx context.Context, args struct {
		A int `json:"a"`
		B int `json:"b"`
	}) (interface{}, error) {
		return map[string]interface{}{"result": args.A + args.B}, nil
	})
	require.NoError(t, err)

	err = registry.Register(echoTool)
	require.NoError(t, err)
	err = registry.Register(mathTool)
	require.NoError(t, err)

	tests := []struct {
		name      string
		toolCalls []types.ToolCall
		wantLen   int
		wantErr   bool
		errCode   string
	}{
		{
			name: "execute multiple tools",
			toolCalls: []types.ToolCall{
				{ID: "1", Name: "echo", Arguments: json.RawMessage(`{"query": "hello"}`)},
				{ID: "2", Name: "add", Arguments: json.RawMessage(`{"a": 5, "b": 3}`)},
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name:      "too many tools",
			toolCalls: make([]types.ToolCall, 9), // Exceeds limit of 8
			wantErr:   true,
			errCode:   "too_many_tools",
		},
		{
			name: "tool not found",
			toolCalls: []types.ToolCall{
				{ID: "1", Name: "nonexistent", Arguments: json.RawMessage(`{}`)},
			},
			wantLen: 1,
			wantErr: false, // Individual tool errors don't fail the whole batch
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := registry.ExecuteToolCalls(context.Background(), tt.toolCalls)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.errCode != "" {
					var toolErr *ToolError
					assert.ErrorAs(t, err, &toolErr)
					assert.Equal(t, tt.errCode, toolErr.Code)
				}
			} else {
				assert.NoError(t, err)
				assert.Len(t, results, tt.wantLen)

				// Check individual results
				if len(results) > 0 {
					for i, result := range results {
						assert.Equal(t, tt.toolCalls[i].ID, result.ID)
						assert.Equal(t, tt.toolCalls[i].Name, result.Name)
					}
				}
			}
		})
	}
}

func TestRegistry_ExecuteToolCallsWithContext(t *testing.T) {
	registry := NewRegistry()

	// Register a slow tool
	slowTool, err := NewToolFunc("slow", "Slow tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		select {
		case <-time.After(100 * time.Millisecond):
			return "done", nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	require.NoError(t, err)

	err = registry.Register(slowTool)
	require.NoError(t, err)

	// Test context cancellation
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	toolCalls := []types.ToolCall{
		{ID: "1", Name: "slow", Arguments: json.RawMessage(`{"query": "test"}`)},
		{ID: "2", Name: "slow", Arguments: json.RawMessage(`{"query": "test2"}`)},
	}

	results, err := registry.ExecuteToolCalls(ctx, toolCalls)

	// Should return context error
	assert.Error(t, err)
	assert.Equal(t, context.DeadlineExceeded, err)

	// Should have partial results
	assert.Len(t, results, 1) // Only first tool should have executed
	assert.True(t, results[0].HasError())
}

func TestRegistry_ThreadSafety(t *testing.T) {
	registry := NewRegistry()

	// Test concurrent registration and access
	var wg sync.WaitGroup
	numGoroutines := 10

	// Concurrent registration
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			tool, err := NewToolFunc(
				fmt.Sprintf("tool_%d", id),
				fmt.Sprintf("Tool %d", id),
				func(ctx context.Context, args SimpleArgs) (interface{}, error) {
					return id, nil
				},
			)
			require.NoError(t, err)

			err = registry.Register(tool)
			assert.NoError(t, err)
		}(i)
	}

	// Concurrent access
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			// Try to get tools (some may not exist yet)
			registry.List()
			registry.Get(fmt.Sprintf("tool_%d", id))
			registry.GetDefinitions()
		}(i)
	}

	wg.Wait()

	// Verify all tools were registered
	names := registry.List()
	assert.Len(t, names, numGoroutines)
}

func TestToolCallResult(t *testing.T) {
	result := ToolCallResult{
		ID:     "test_id",
		Name:   "test_tool",
		Result: "success",
		Error:  nil,
	}

	// Test successful result
	assert.False(t, result.HasError())
	assert.Equal(t, "", result.GetErrorCode())

	event := result.ToToolResultEvent()
	assert.Equal(t, "test_id", event.ID)
	assert.Equal(t, "success", event.Result)

	// Test error result
	toolErr := &ToolError{Code: "test_error", Message: "Test error"}
	result.Error = toolErr

	assert.True(t, result.HasError())
	assert.Equal(t, "test_error", result.GetErrorCode())

	// Test non-tool error
	result.Error = assert.AnError
	assert.True(t, result.HasError())
	assert.Equal(t, "unknown_error", result.GetErrorCode())
}
