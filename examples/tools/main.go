package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/example/go-ai-sdk/internal/tools"
	"github.com/example/go-ai-sdk/internal/types"
)

// WeatherArgs represents arguments for getting weather information
type WeatherArgs struct {
	Location string `json:"location" jsonschema:"required,description=Location to get weather for"`
	Units    string `json:"units,omitempty" jsonschema:"description=Temperature units,enum=celsius,enum=fahrenheit"`
}

// CalculatorArgs represents arguments for mathematical operations
type CalculatorArgs struct {
	Operation string  `json:"operation" jsonschema:"required,description=Mathematical operation,enum=add,enum=subtract,enum=multiply,enum=divide"`
	A         float64 `json:"a" jsonschema:"required,description=First number"`
	B         float64 `json:"b" jsonschema:"required,description=Second number"`
}

func main() {
	// Create a new tool registry
	registry := tools.NewRegistry()

	// Register a weather tool
	weatherTool, err := tools.NewToolFunc("get_weather", "Get current weather for a location",
		func(ctx context.Context, args WeatherArgs) (interface{}, error) {
			units := args.Units
			if units == "" {
				units = "celsius"
			}

			// Simulate weather API call
			return map[string]interface{}{
				"location":    args.Location,
				"temperature": 22.5,
				"units":       units,
				"condition":   "sunny",
				"humidity":    65,
			}, nil
		})
	if err != nil {
		log.Fatal(err)
	}

	if err := registry.Register(weatherTool); err != nil {
		log.Fatal(err)
	}

	// Register a calculator tool
	calcTool, err := tools.NewToolFunc("calculate", "Perform mathematical calculations",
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
					return nil, &tools.ToolError{
						Code:    "division_by_zero",
						Message: "Cannot divide by zero",
					}
				}
				result = args.A / args.B
			default:
				return nil, &tools.ToolError{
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
	if err != nil {
		log.Fatal(err)
	}

	if err := registry.Register(calcTool); err != nil {
		log.Fatal(err)
	}

	// Get tool definitions (for sending to AI providers)
	definitions := registry.GetDefinitions()
	fmt.Printf("Registered %d tools:\n", len(definitions))
	for _, def := range definitions {
		fmt.Printf("- %s: %s\n", def.Name, def.Description)
	}
	fmt.Println()

	// Simulate tool calls from an AI model
	toolCalls := []types.ToolCall{
		{
			ID:        "call_1",
			Name:      "get_weather",
			Arguments: json.RawMessage(`{"location": "San Francisco", "units": "fahrenheit"}`),
		},
		{
			ID:        "call_2",
			Name:      "calculate",
			Arguments: json.RawMessage(`{"operation": "multiply", "a": 15, "b": 3}`),
		},
		{
			ID:        "call_3",
			Name:      "calculate",
			Arguments: json.RawMessage(`{"operation": "divide", "a": 10, "b": 0}`), // This will error
		},
	}

	// Execute tool calls
	ctx := context.Background()
	results, err := registry.ExecuteToolCalls(ctx, toolCalls)
	if err != nil {
		log.Printf("Error executing tool calls: %v", err)
		return
	}

	// Process results
	fmt.Printf("Executed %d tool calls:\n", len(results))
	for _, result := range results {
		fmt.Printf("\nTool Call ID: %s\n", result.ID)
		fmt.Printf("Tool Name: %s\n", result.Name)

		if result.HasError() {
			fmt.Printf("Error: %s (%s)\n", result.Error.Error(), result.GetErrorCode())
		} else {
			resultJSON, _ := json.MarshalIndent(result.Result, "", "  ")
			fmt.Printf("Result: %s\n", string(resultJSON))
		}
	}

	// Demonstrate schema generation
	fmt.Println("\n--- Tool Schemas ---")
	for _, def := range definitions {
		fmt.Printf("\n%s Schema:\n", def.Name)
		schemaJSON, _ := json.MarshalIndent(def.Schema, "", "  ")
		fmt.Println(string(schemaJSON))
	}
}
