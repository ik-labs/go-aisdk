// Package tools provides a type-safe tool system for AI function calling.
//
// This package implements a comprehensive tool registration and execution framework
// that allows AI models to call Go functions with automatic JSON schema generation,
// argument validation, and result size limiting.
//
// # Key Features
//
//   - Type-safe tool definitions using Go generics
//   - Automatic JSON schema generation from Go structs
//   - Thread-safe tool registry with registration and lookup
//   - Sequential tool execution with context cancellation support
//   - Size limits for arguments (64KB) and results (64KB)
//   - Maximum 8 tools per execution turn
//   - Comprehensive error handling with typed error codes
//
// # Basic Usage
//
//	// Define argument types
//	type WeatherArgs struct {
//		Location string `json:"location" jsonschema:"required,description=Location to get weather for"`
//		Units    string `json:"units,omitempty" jsonschema:"description=Temperature units,enum=celsius,enum=fahrenheit"`
//	}
//
//	// Create a tool registry
//	registry := tools.NewRegistry()
//
//	// Register a tool
//	weatherTool, err := tools.NewToolFunc("get_weather", "Get current weather",
//		func(ctx context.Context, args WeatherArgs) (interface{}, error) {
//			// Tool implementation
//			return map[string]interface{}{
//				"location": args.Location,
//				"temperature": 22.5,
//				"condition": "sunny",
//			}, nil
//		})
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	err = registry.Register(weatherTool)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Get tool definitions for AI providers
//	definitions := registry.GetDefinitions()
//
//	// Execute tool calls from AI
//	toolCalls := []types.ToolCall{
//		{
//			ID:        "call_1",
//			Name:      "get_weather",
//			Arguments: json.RawMessage(`{"location": "San Francisco"}`),
//		},
//	}
//
//	results, err := registry.ExecuteToolCalls(ctx, toolCalls)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	for _, result := range results {
//		if result.HasError() {
//			fmt.Printf("Tool error: %s\n", result.Error)
//		} else {
//			fmt.Printf("Tool result: %+v\n", result.Result)
//		}
//	}
//
// # Schema Generation
//
// The package automatically generates JSON schemas from Go struct types using
// reflection and the github.com/invopop/jsonschema library. You can use
// jsonschema struct tags to control schema generation:
//
//	type Args struct {
//		Name     string   `json:"name" jsonschema:"required,description=User name"`
//		Age      int      `json:"age,omitempty" jsonschema:"minimum=0,maximum=150"`
//		Tags     []string `json:"tags,omitempty" jsonschema:"description=User tags"`
//		Active   bool     `json:"active" jsonschema:"description=Whether user is active"`
//		Category string   `json:"category" jsonschema:"enum=admin,enum=user,enum=guest"`
//	}
//
// # Error Handling
//
// Tools can return ToolError instances for structured error handling:
//
//	func myTool(ctx context.Context, args MyArgs) (interface{}, error) {
//		if args.Value < 0 {
//			return nil, &tools.ToolError{
//				Code:    "invalid_value",
//				Message: "Value must be non-negative",
//				Data:    map[string]interface{}{"value": args.Value},
//			}
//		}
//		// ... tool logic
//		return result, nil
//	}
//
// # Size Limits and Safety
//
// The tool system enforces several safety limits:
//
//   - Tool arguments are limited to 64KB
//   - Tool results are limited to 64KB
//   - Maximum 8 tools can be executed per turn
//   - Tool execution respects context cancellation
//   - All operations are thread-safe
//
// These limits prevent resource exhaustion and ensure predictable performance
// in production environments.
//
// # Integration with AI Providers
//
// The tool system integrates seamlessly with AI provider APIs:
//
//	// Get tool definitions for API requests
//	definitions := registry.GetDefinitions()
//
//	// Convert to provider-specific format
//	apiTools := make([]ProviderTool, len(definitions))
//	for i, def := range definitions {
//		apiTools[i] = ProviderTool{
//			Name:        def.Name,
//			Description: def.Description,
//			Parameters:  def.Schema,
//		}
//	}
//
//	// Send to AI provider...
//	// Receive tool calls...
//
//	// Execute tool calls
//	results, err := registry.ExecuteToolCalls(ctx, toolCalls)
//
//	// Convert results to provider format and send back...
package tools
