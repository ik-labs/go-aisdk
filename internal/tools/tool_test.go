package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test types for schema generation
type SimpleArgs struct {
	Query string `json:"query" jsonschema:"required,description=Search query"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Maximum results"`
}

type ComplexArgs struct {
	Name     string            `json:"name" jsonschema:"required"`
	Tags     []string          `json:"tags,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Config   NestedConfig      `json:"config"`
}

type NestedConfig struct {
	Enabled bool    `json:"enabled"`
	Timeout float64 `json:"timeout"`
}

func TestNewToolFunc(t *testing.T) {
	tests := []struct {
		name        string
		toolName    string
		description string
		handler     func(ctx context.Context, args SimpleArgs) (interface{}, error)
		wantErr     bool
		errMsg      string
	}{
		{
			name:        "valid tool",
			toolName:    "search",
			description: "Search for information",
			handler: func(ctx context.Context, args SimpleArgs) (interface{}, error) {
				return map[string]interface{}{"results": []string{"result1", "result2"}}, nil
			},
			wantErr: false,
		},
		{
			name:        "empty name",
			toolName:    "",
			description: "Search for information",
			handler: func(ctx context.Context, args SimpleArgs) (interface{}, error) {
				return nil, nil
			},
			wantErr: true,
			errMsg:  "tool name cannot be empty",
		},
		{
			name:        "nil handler",
			toolName:    "search",
			description: "Search for information",
			handler:     nil,
			wantErr:     true,
			errMsg:      "tool handler cannot be nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool, err := NewToolFunc(tt.toolName, tt.description, tt.handler)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, tool)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, tool)
				assert.Equal(t, tt.toolName, tool.Name())
				assert.Equal(t, tt.description, tool.Description())
				assert.NotNil(t, tool.Schema())
			}
		})
	}
}

func TestToolFunc_SchemaGeneration(t *testing.T) {
	tool, err := NewToolFunc("test", "Test tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return nil, nil
	})
	require.NoError(t, err)

	schema := tool.Schema()
	require.NotNil(t, schema)

	// Convert schema to JSON to inspect structure
	schemaBytes, err := json.Marshal(schema)
	require.NoError(t, err)

	var schemaMap map[string]interface{}
	err = json.Unmarshal(schemaBytes, &schemaMap)
	require.NoError(t, err)

	// The schema uses $ref structure, so we need to look in $defs
	defs, ok := schemaMap["$defs"].(map[string]interface{})
	require.True(t, ok, "schema should have $defs field")

	simpleArgsDef, ok := defs["SimpleArgs"].(map[string]interface{})
	require.True(t, ok, "should have SimpleArgs definition")

	properties, ok := simpleArgsDef["properties"].(map[string]interface{})
	require.True(t, ok, "SimpleArgs should have properties field")

	// Check query field
	queryProp, ok := properties["query"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "string", queryProp["type"])
	assert.Equal(t, "Search query", queryProp["description"])

	// Check limit field
	limitProp, ok := properties["limit"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "integer", limitProp["type"])
	assert.Equal(t, "Maximum results", limitProp["description"])

	// Check required fields
	required, ok := simpleArgsDef["required"].([]interface{})
	require.True(t, ok)
	assert.Contains(t, required, "query")
	assert.NotContains(t, required, "limit")
}

func TestToolFunc_Execute(t *testing.T) {
	tool, err := NewToolFunc("search", "Search tool", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return map[string]interface{}{
			"query":   args.Query,
			"limit":   args.Limit,
			"results": []string{"result1", "result2"},
		}, nil
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		args    string
		want    map[string]interface{}
		wantErr bool
		errCode string
	}{
		{
			name: "valid args",
			args: `{"query": "test search", "limit": 10}`,
			want: map[string]interface{}{
				"query":   "test search",
				"limit":   10, // Keep as int since we're not going through JSON
				"results": []string{"result1", "result2"},
			},
			wantErr: false,
		},
		{
			name:    "invalid JSON",
			args:    `{"query": "test", "limit":}`,
			wantErr: true,
			errCode: "invalid_args",
		},
		{
			name:    "args too large",
			args:    `{"query": "` + strings.Repeat("x", 64*1024) + `"}`,
			wantErr: true,
			errCode: "args_too_large",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := tool.Execute(context.Background(), json.RawMessage(tt.args))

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

func TestToolFunc_ExecuteResultSizeLimit(t *testing.T) {
	// Create a tool that returns a large result
	tool, err := NewToolFunc("large_result", "Tool with large result", func(ctx context.Context, args SimpleArgs) (interface{}, error) {
		return map[string]interface{}{
			"data": strings.Repeat("x", 64*1024+1), // Exceed 64KB limit
		}, nil
	})
	require.NoError(t, err)

	result, err := tool.Execute(context.Background(), json.RawMessage(`{"query": "test"}`))

	assert.Error(t, err)
	assert.Nil(t, result)

	var toolErr *ToolError
	assert.ErrorAs(t, err, &toolErr)
	assert.Equal(t, "result_too_large", toolErr.Code)
}

func TestToolError(t *testing.T) {
	err1 := &ToolError{Code: "test_error", Message: "Test message"}
	err2 := &ToolError{Code: "test_error", Message: "Different message"}
	err3 := &ToolError{Code: "different_error", Message: "Test message"}

	// Test Error() method
	assert.Equal(t, "tool error [test_error]: Test message", err1.Error())

	// Test Is() method
	assert.True(t, err1.Is(err2))            // Same code
	assert.False(t, err1.Is(err3))           // Different code
	assert.False(t, err1.Is(assert.AnError)) // Different type

	// Test predefined errors
	assert.Equal(t, "args_too_large", ErrArgsTooBig.Code)
	assert.Equal(t, "result_too_large", ErrResultTooBig.Code)
	assert.Equal(t, "invalid_args", ErrInvalidArgs.Code)
	assert.Equal(t, "execution_failed", ErrExecutionFailed.Code)
}

func TestComplexSchemaGeneration(t *testing.T) {
	tool, err := NewToolFunc("complex", "Complex tool", func(ctx context.Context, args ComplexArgs) (interface{}, error) {
		return nil, nil
	})
	require.NoError(t, err)

	schema := tool.Schema()
	require.NotNil(t, schema)

	// Convert to JSON and back to inspect
	schemaBytes, err := json.Marshal(schema)
	require.NoError(t, err)

	var schemaMap map[string]interface{}
	err = json.Unmarshal(schemaBytes, &schemaMap)
	require.NoError(t, err)

	// The schema uses $ref structure, so we need to look in $defs
	defs, ok := schemaMap["$defs"].(map[string]interface{})
	require.True(t, ok, "schema should have $defs field")

	complexArgsDef, ok := defs["ComplexArgs"].(map[string]interface{})
	require.True(t, ok, "should have ComplexArgs definition")

	properties, ok := complexArgsDef["properties"].(map[string]interface{})
	require.True(t, ok, "ComplexArgs should have properties field")

	// Check nested object
	configProp, ok := properties["config"].(map[string]interface{})
	require.True(t, ok)

	// Config should be a $ref to NestedConfig
	_, ok = configProp["$ref"].(string)
	if ok {
		// If it's a reference, check the referenced definition
		nestedConfigDef, ok := defs["NestedConfig"].(map[string]interface{})
		require.True(t, ok, "should have NestedConfig definition")

		configProps, ok := nestedConfigDef["properties"].(map[string]interface{})
		require.True(t, ok)

		enabledProp, ok := configProps["enabled"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "boolean", enabledProp["type"])

		timeoutProp, ok := configProps["timeout"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "number", timeoutProp["type"])
	} else {
		// If it's inline, check directly
		assert.Equal(t, "object", configProp["type"])
		configProps, ok := configProp["properties"].(map[string]interface{})
		require.True(t, ok)

		enabledProp, ok := configProps["enabled"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "boolean", enabledProp["type"])

		timeoutProp, ok := configProps["timeout"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "number", timeoutProp["type"])
	}

	// Check array field
	tagsProp, ok := properties["tags"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "array", tagsProp["type"])

	// Check map field
	metadataProp, ok := properties["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "object", metadataProp["type"])
}
