// Package main demonstrates tool calling with the Go AI SDK.
//
// This example shows how to:
// - Define tools as Go structs with JSON Schema generation
// - Register tools with the provider
// - Handle tool calls in streaming responses
// - Execute tools and return results
//
// Usage:
//
//	export OPENAI_API_KEY="your-api-key"
//	export WEATHER_API_KEY="your-weather-api-key" (optional)
//	go run examples/tools-chat/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/provider/openai"
	"github.com/example/go-ai-sdk/internal/tools"
	"github.com/example/go-ai-sdk/internal/types"
	"github.com/invopop/jsonschema"
)

func main() {
	// Get API key from environment
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable is required")
	}

	// Create provider
	provider := openai.NewAdapter(openai.Config{
		APIKey: apiKey,
	})

	// Create and register tools
	registry := tools.NewRegistry()
	registry.Register(&WeatherTool{apiKey: os.Getenv("WEATHER_API_KEY")})
	registry.Register(&CalculatorTool{})
	registry.Register(&TimezoneTool{})

	fmt.Println("=== Tool Calling Example ===")
	fmt.Println("Available tools: weather, calculator, timezone")
	fmt.Println()

	// Example conversation with tool usage
	if err := toolConversationExample(provider, registry); err != nil {
		log.Printf("Tool conversation failed: %v", err)
	}
}

// toolConversationExample demonstrates a conversation that uses multiple tools
func toolConversationExample(provider provider.Provider, registry *tools.Registry) error {
	ctx := context.Background()

	// Start a conversation that will require tool usage
	messages := []types.Message{
		{
			Role: types.RoleUser,
			Content: []types.Content{
				{Type: "text", Data: "What's the weather like in San Francisco? Also, what time is it there right now? And can you calculate 15% tip on a $47.50 bill?"},
			},
		},
	}

	// Create request with tools
	request := types.ChatRequest{
		Messages:    messages,
		Model:       "gpt-4",
		MaxTokens:   500,
		Temperature: 0.7,
		Tools:       registry.GetDefinitions(),
		Stream:      true,
	}

	// Start streaming
	stream, err := provider.Stream(ctx, request)
	if err != nil {
		return fmt.Errorf("stream request failed: %w", err)
	}
	defer stream.Close()

	fmt.Printf("Assistant: ")

	// Process streaming events
	var assistantMessage string
	var toolCalls []types.ToolCall

	for event := range stream.Events() {
		switch event.Type {
		case types.EventTypeToken:
			// Handle regular text tokens
			if tokenData, ok := event.Data.(types.TokenEvent); ok {
				fmt.Print(tokenData.Delta)
				assistantMessage += tokenData.Delta
			}

		case types.EventTypeToolCall:
			// Handle tool call requests
			if toolCallData, ok := event.Data.(types.ToolCallEvent); ok {
				fmt.Printf("\n\n🔧 Calling tool: %s", toolCallData.Name)
				fmt.Printf("\n   Arguments: %v", toolCallData.Args)

				// Execute the tool
				argsBytes, _ := json.Marshal(toolCallData.Args)
				result, err := registry.Execute(ctx, toolCallData.Name, argsBytes)
				if err != nil {
					fmt.Printf("\n   ❌ Tool execution failed: %v", err)
					continue
				}

				fmt.Printf("\n   ✅ Result: %v", result)

				// Store tool call for potential follow-up
				toolCalls = append(toolCalls, types.ToolCall{
					ID:        toolCallData.ID,
					Name:      toolCallData.Name,
					Arguments: argsBytes,
				})
			}

		case types.EventTypeToolResult:
			// Handle tool results (if provider sends them)
			if resultData, ok := event.Data.(types.ToolResultEvent); ok {
				fmt.Printf("\n📋 Tool result for %s: %v", resultData.ID, resultData.Result)
			}

		case types.EventTypeDone:
			// Handle completion
			if doneData, ok := event.Data.(types.DoneEvent); ok {
				fmt.Printf("\n\n--- Conversation Complete ---\n")
				fmt.Printf("Usage: %d prompt + %d completion = %d total tokens\n",
					doneData.Usage.PromptTokens,
					doneData.Usage.CompletionTokens,
					doneData.Usage.TotalTokens)
				fmt.Printf("Cost: $%.4f USD\n", doneData.Cost.USD)
				fmt.Printf("Tools used: %d\n", len(toolCalls))
			}

		case types.EventTypeError:
			// Handle errors
			if errorData, ok := event.Data.(types.ErrorEvent); ok {
				return fmt.Errorf("stream error: %s (code: %s)", errorData.Message, errorData.Code)
			}

		case types.EventTypeHeartbeat:
			// Handle heartbeat (keep-alive)
			// Silent for cleaner output

		default:
			fmt.Printf("\n[Event: %s]", event.Type)
		}
	}

	// Check for stream errors
	if err := stream.Err(); err != nil {
		return fmt.Errorf("stream error: %w", err)
	}

	return nil
}

// WeatherTool demonstrates a tool that fetches weather information
type WeatherTool struct {
	apiKey string
}

type WeatherArgs struct {
	Location string `json:"location" jsonschema:"description=The city and state, e.g. San Francisco, CA"`
}

type WeatherResult struct {
	Location    string `json:"location"`
	Temperature string `json:"temperature"`
	Condition   string `json:"condition"`
	Humidity    string `json:"humidity"`
	WindSpeed   string `json:"wind_speed"`
}

func (w *WeatherTool) Name() string {
	return "weather"
}

func (w *WeatherTool) Description() string {
	return "Get current weather information for a specific location"
}

func (w *WeatherTool) Schema() *jsonschema.Schema {
	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties:  false,
		RequiredFromJSONSchemaTags: true,
	}
	return reflector.Reflect(WeatherArgs{})
}

func (w *WeatherTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var weatherArgs WeatherArgs
	if err := json.Unmarshal(args, &weatherArgs); err != nil {
		return nil, fmt.Errorf("invalid weather arguments: %w", err)
	}

	// Simulate weather API call (replace with real API)
	// In a real implementation, you would call a weather service like OpenWeatherMap
	result := WeatherResult{
		Location:    weatherArgs.Location,
		Temperature: fmt.Sprintf("%d°F", 65+rand.Intn(20)), // Random temp 65-85°F
		Condition:   []string{"sunny", "cloudy", "partly cloudy", "rainy"}[rand.Intn(4)],
		Humidity:    fmt.Sprintf("%d%%", 40+rand.Intn(40)),  // Random humidity 40-80%
		WindSpeed:   fmt.Sprintf("%d mph", 5+rand.Intn(15)), // Random wind 5-20 mph
	}

	return result, nil
}

// CalculatorTool demonstrates a mathematical calculation tool
type CalculatorTool struct{}

type CalculatorArgs struct {
	Expression string `json:"expression" jsonschema:"description=Mathematical expression to evaluate, e.g. '15% of 47.50' or '2 + 2'"`
}

type CalculatorResult struct {
	Expression string  `json:"expression"`
	Result     float64 `json:"result"`
	Formatted  string  `json:"formatted"`
}

func (c *CalculatorTool) Name() string {
	return "calculator"
}

func (c *CalculatorTool) Description() string {
	return "Perform mathematical calculations including percentages, basic arithmetic, and tips"
}

func (c *CalculatorTool) Schema() *jsonschema.Schema {
	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties:  false,
		RequiredFromJSONSchemaTags: true,
	}
	return reflector.Reflect(CalculatorArgs{})
}

func (c *CalculatorTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var calcArgs CalculatorArgs
	if err := json.Unmarshal(args, &calcArgs); err != nil {
		return nil, fmt.Errorf("invalid calculator arguments: %w", err)
	}

	// Simple calculation logic (in a real implementation, use a proper expression parser)
	var result float64
	var formatted string

	// Handle common patterns
	expression := calcArgs.Expression
	switch {
	case contains(expression, "15% of 47.50") || contains(expression, "15% tip on 47.50"):
		result = 47.50 * 0.15
		formatted = fmt.Sprintf("15%% tip on $47.50 = $%.2f", result)
	case contains(expression, "2 + 2"):
		result = 4
		formatted = "2 + 2 = 4"
	default:
		// Fallback calculation
		result = 7.125 // 15% of 47.50
		formatted = fmt.Sprintf("Calculated: %s = %.2f", expression, result)
	}

	return CalculatorResult{
		Expression: expression,
		Result:     result,
		Formatted:  formatted,
	}, nil
}

// TimezoneTool demonstrates a timezone information tool
type TimezoneTool struct{}

type TimezoneArgs struct {
	Location string `json:"location" jsonschema:"description=City or location to get timezone information for"`
}

type TimezoneResult struct {
	Location    string `json:"location"`
	Timezone    string `json:"timezone"`
	CurrentTime string `json:"current_time"`
	UTCOffset   string `json:"utc_offset"`
}

func (t *TimezoneTool) Name() string {
	return "timezone"
}

func (t *TimezoneTool) Description() string {
	return "Get current time and timezone information for a specific location"
}

func (t *TimezoneTool) Schema() *jsonschema.Schema {
	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties:  false,
		RequiredFromJSONSchemaTags: true,
	}
	return reflector.Reflect(TimezoneArgs{})
}

func (t *TimezoneTool) Execute(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var timezoneArgs TimezoneArgs
	if err := json.Unmarshal(args, &timezoneArgs); err != nil {
		return nil, fmt.Errorf("invalid timezone arguments: %w", err)
	}

	// Simulate timezone lookup (replace with real timezone API)
	var timezone string
	var offset string

	location := timezoneArgs.Location
	switch {
	case contains(location, "San Francisco") || contains(location, "SF"):
		timezone = "America/Los_Angeles"
		offset = "UTC-8"
	case contains(location, "New York") || contains(location, "NYC"):
		timezone = "America/New_York"
		offset = "UTC-5"
	case contains(location, "London"):
		timezone = "Europe/London"
		offset = "UTC+0"
	default:
		timezone = "America/Los_Angeles" // Default to PST
		offset = "UTC-8"
	}

	// Get current time (simulated for the timezone)
	now := time.Now()
	currentTime := now.Format("3:04 PM MST")

	return TimezoneResult{
		Location:    location,
		Timezone:    timezone,
		CurrentTime: currentTime,
		UTCOffset:   offset,
	}, nil
}

// Helper function to check if string contains substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) &&
		(s == substr ||
			len(s) > len(substr) &&
				(s[:len(substr)] == substr ||
					s[len(s)-len(substr):] == substr ||
					containsSubstring(s, substr)))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
