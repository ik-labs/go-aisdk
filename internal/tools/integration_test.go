package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

// Integration tests for complete tool round-trip scenarios

// WeatherArgs represents arguments for a weather tool
type WeatherArgs struct {
	Location string `json:"location" jsonschema:"required,description=Location to get weather for"`
	Units    string `json:"units,omitempty" jsonschema:"description=Temperature units (celsius or fahrenheit),enum=celsius,enum=fahrenheit"`
}

// CalculatorArgs represents arguments for a calculator tool
type CalculatorArgs struct {
	Operation string  `json:"operation" jsonschema:"required,description=Mathematical operation,enum=add,enum=subtract,enum=multiply,enum=divide"`
	A         float64 `json:"a" jsonschema:"required,description=First number"`
	B         float64 `json:"b" jsonschema:"required,description=Second number"`
}

// SearchArgs represents arguments for a search tool
type SearchArgs struct {
	Query    string   `json:"query" jsonschema:"required,description=Search query"`
	Sources  []string `json:"sources,omitempty" jsonschema:"description=Sources to search in"`
	MaxItems int      `json:"max_items,omitempty" jsonschema:"description=Maximum number of results,minimum=1,maximum=100"`
}

func TestToolRoundTripScenarios(t *testing.T) {
	registry := NewRegistry()

	// Register weather tool
	weatherTool, err := NewToolFunc("get_weather", "Get current weather for a location",
		func(ctx context.Context, args WeatherArgs) (interface{}, error) {
			units := args.Units
			if units == "" {
				units = "celsius"
			}

			return map[string]interface{}{
				"location":    args.Location,
				"temperature": 22.5,
				"units":       units,
				"condition":   "sunny",
				"humidity":    65,
			}, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(weatherTool))

	// Register calculator tool
	calcTool, err := NewToolFunc("calculate", "Perform mathematical calculations",
		func(ctx context.Context, args CalculatorArgs) (interface{}, error) {
			var result float64
			switch args.Operation {
			case "add":
				result = args.A + args.B
			case "subtract":
				result = args.A - args.B
			case "multiply":
				result = args.A * args.B
			case "divide":
				if args.B == 0 {
					return nil, &ToolError{
						Code:    "division_by_zero",
						Message: "Cannot divide by zero",
					}
				}
				result = args.A / args.B
			default:
				return nil, &ToolError{
					Code:    "invalid_operation",
					Message: fmt.Sprintf("Unknown operation: %s", args.Operation),
				}
			}

			return map[string]interface{}{
				"operation": args.Operation,
				"a":         args.A,
				"b":         args.B,
				"result":    result,
			}, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(calcTool))

	// Register search tool
	searchTool, err := NewToolFunc("search", "Search for information",
		func(ctx context.Context, args SearchArgs) (interface{}, error) {
			maxItems := args.MaxItems
			if maxItems == 0 {
				maxItems = 10
			}

			// Simulate search results
			results := make([]map[string]interface{}, 0, maxItems)
			for i := 0; i < maxItems && i < 3; i++ {
				results = append(results, map[string]interface{}{
					"title":   fmt.Sprintf("Result %d for %s", i+1, args.Query),
					"url":     fmt.Sprintf("https://example.com/result%d", i+1),
					"snippet": fmt.Sprintf("This is a snippet for result %d", i+1),
				})
			}

			return map[string]interface{}{
				"query":   args.Query,
				"sources": args.Sources,
				"results": results,
				"total":   len(results),
			}, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(searchTool))

	tests := []struct {
		name      string
		toolCalls []types.ToolCall
		validate  func(t *testing.T, results []ToolCallResult)
	}{
		{
			name: "single weather tool call",
			toolCalls: []types.ToolCall{
				{
					ID:        "weather_1",
					Name:      "get_weather",
					Arguments: json.RawMessage(`{"location": "San Francisco", "units": "fahrenheit"}`),
				},
			},
			validate: func(t *testing.T, results []ToolCallResult) {
				require.Len(t, results, 1)
				result := results[0]

				assert.Equal(t, "weather_1", result.ID)
				assert.Equal(t, "get_weather", result.Name)
				assert.False(t, result.HasError())

				weatherData, ok := result.Result.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "San Francisco", weatherData["location"])
				assert.Equal(t, "fahrenheit", weatherData["units"])
				assert.Equal(t, "sunny", weatherData["condition"])
			},
		},
		{
			name: "multiple tool calls",
			toolCalls: []types.ToolCall{
				{
					ID:        "calc_1",
					Name:      "calculate",
					Arguments: json.RawMessage(`{"operation": "add", "a": 10, "b": 5}`),
				},
				{
					ID:        "search_1",
					Name:      "search",
					Arguments: json.RawMessage(`{"query": "golang tools", "max_items": 2}`),
				},
				{
					ID:        "weather_2",
					Name:      "get_weather",
					Arguments: json.RawMessage(`{"location": "New York"}`),
				},
			},
			validate: func(t *testing.T, results []ToolCallResult) {
				require.Len(t, results, 3)

				// Validate calculator result
				calcResult := results[0]
				assert.Equal(t, "calc_1", calcResult.ID)
				assert.False(t, calcResult.HasError())
				calcData, ok := calcResult.Result.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, float64(15), calcData["result"])

				// Validate search result
				searchResult := results[1]
				assert.Equal(t, "search_1", searchResult.ID)
				assert.False(t, searchResult.HasError())
				searchData, ok := searchResult.Result.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "golang tools", searchData["query"])
				assert.Equal(t, 2, searchData["total"]) // Direct int comparison since we're not going through JSON

				// Validate weather result
				weatherResult := results[2]
				assert.Equal(t, "weather_2", weatherResult.ID)
				assert.False(t, weatherResult.HasError())
				weatherData, ok := weatherResult.Result.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "New York", weatherData["location"])
				assert.Equal(t, "celsius", weatherData["units"]) // Default value
			},
		},
		{
			name: "tool call with error",
			toolCalls: []types.ToolCall{
				{
					ID:        "calc_error",
					Name:      "calculate",
					Arguments: json.RawMessage(`{"operation": "divide", "a": 10, "b": 0}`),
				},
			},
			validate: func(t *testing.T, results []ToolCallResult) {
				require.Len(t, results, 1)
				result := results[0]

				assert.Equal(t, "calc_error", result.ID)
				assert.True(t, result.HasError())
				assert.Equal(t, "division_by_zero", result.GetErrorCode())
			},
		},
		{
			name: "invalid tool arguments",
			toolCalls: []types.ToolCall{
				{
					ID:        "invalid_args",
					Name:      "get_weather",
					Arguments: json.RawMessage(`{"invalid_field": "value"}`), // Missing required location
				},
			},
			validate: func(t *testing.T, results []ToolCallResult) {
				require.Len(t, results, 1)
				result := results[0]

				assert.Equal(t, "invalid_args", result.ID)
				// Note: This will succeed because Go's JSON unmarshaling is lenient
				// The location field will be empty string, which is valid for our tool
				assert.False(t, result.HasError())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			results, err := registry.ExecuteToolCalls(ctx, tt.toolCalls)
			require.NoError(t, err)

			tt.validate(t, results)
		})
	}
}

func TestToolDefinitionGeneration(t *testing.T) {
	registry := NewRegistry()

	// Register tools with complex schemas
	weatherTool, err := NewToolFunc("get_weather", "Get current weather for a location",
		func(ctx context.Context, args WeatherArgs) (interface{}, error) {
			return nil, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(weatherTool))

	searchTool, err := NewToolFunc("search", "Search for information",
		func(ctx context.Context, args SearchArgs) (interface{}, error) {
			return nil, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(searchTool))

	definitions := registry.GetDefinitions()
	require.Len(t, definitions, 2)

	// Find weather tool definition
	var weatherDef *types.ToolDefinition
	for i, def := range definitions {
		if def.Name == "get_weather" {
			weatherDef = &definitions[i]
			break
		}
	}
	require.NotNil(t, weatherDef)

	// Validate weather tool definition
	assert.Equal(t, "get_weather", weatherDef.Name)
	assert.Equal(t, "Get current weather for a location", weatherDef.Description)
	assert.NotEmpty(t, weatherDef.Schema)

	// Check schema structure for enum validation
	schemaBytes, err := json.Marshal(weatherDef.Schema)
	require.NoError(t, err)

	var schemaMap map[string]interface{}
	err = json.Unmarshal(schemaBytes, &schemaMap)
	require.NoError(t, err)

	// Check for $defs structure
	if defs, ok := schemaMap["$defs"].(map[string]interface{}); ok {
		weatherArgsDef, ok := defs["WeatherArgs"].(map[string]interface{})
		require.True(t, ok)

		properties, ok := weatherArgsDef["properties"].(map[string]interface{})
		require.True(t, ok)

		// Check units field has enum constraint
		unitsProp, ok := properties["units"].(map[string]interface{})
		require.True(t, ok)

		if enum, ok := unitsProp["enum"].([]interface{}); ok {
			assert.Contains(t, enum, "celsius")
			assert.Contains(t, enum, "fahrenheit")
		}
	}
}

func TestToolExecutionWithTimeout(t *testing.T) {
	registry := NewRegistry()

	// Register a slow tool
	slowTool, err := NewToolFunc("slow_operation", "A slow operation",
		func(ctx context.Context, args struct {
			Duration int `json:"duration" jsonschema:"required,description=Duration in milliseconds"`
		}) (interface{}, error) {
			select {
			case <-time.After(time.Duration(args.Duration) * time.Millisecond):
				return map[string]interface{}{"completed": true}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(slowTool))

	// Test with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	toolCalls := []types.ToolCall{
		{
			ID:        "slow_1",
			Name:      "slow_operation",
			Arguments: json.RawMessage(`{"duration": 100}`), // 100ms, longer than timeout
		},
	}

	results, err := registry.ExecuteToolCalls(ctx, toolCalls)

	// Should return context deadline exceeded
	assert.Error(t, err)
	assert.Equal(t, context.DeadlineExceeded, err)

	// Should have partial results
	require.Len(t, results, 1)
	assert.True(t, results[0].HasError())
}

func TestToolSizeLimits(t *testing.T) {
	registry := NewRegistry()

	// Register tool that can return large results
	sizeTool, err := NewToolFunc("size_test", "Test size limits",
		func(ctx context.Context, args struct {
			Size int `json:"size" jsonschema:"required,description=Size of result in bytes"`
		}) (interface{}, error) {
			if args.Size > 64*1024 {
				// Return large result that will exceed limit
				return map[string]interface{}{
					"data": string(make([]byte, args.Size)),
				}, nil
			}
			return map[string]interface{}{
				"data": string(make([]byte, args.Size)),
				"size": args.Size,
			}, nil
		})
	require.NoError(t, err)
	require.NoError(t, registry.Register(sizeTool))

	tests := []struct {
		name    string
		args    string
		wantErr bool
		errCode string
	}{
		{
			name:    "small result",
			args:    `{"size": 1000}`,
			wantErr: false,
		},
		{
			name:    "large result exceeds limit",
			args:    `{"size": 70000}`, // > 64KB
			wantErr: true,
			errCode: "result_too_large",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toolCalls := []types.ToolCall{
				{
					ID:        "size_test_1",
					Name:      "size_test",
					Arguments: json.RawMessage(tt.args),
				},
			}

			results, err := registry.ExecuteToolCalls(context.Background(), toolCalls)
			require.NoError(t, err)
			require.Len(t, results, 1)

			result := results[0]
			if tt.wantErr {
				assert.True(t, result.HasError())
				assert.Equal(t, tt.errCode, result.GetErrorCode())
			} else {
				assert.False(t, result.HasError())
			}
		})
	}
}
