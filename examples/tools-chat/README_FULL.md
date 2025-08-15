# Tools Chat Example - Complete Documentation

This example demonstrates the powerful tool calling capabilities of the Go AI SDK, showing how to create type-safe tools that the AI can call during conversations.

## Features Demonstrated

- **Tool Definition**: Creating tools as Go structs with JSON Schema
- **Tool Registration**: Registering multiple tools with a registry
- **Tool Execution**: Handling tool calls in streaming responses
- **Multiple Tools**: Weather, calculator, and timezone tools
- **Error Handling**: Proper tool execution error management
- **Type Safety**: Compile-time type checking for tool arguments

## Prerequisites

- Go 1.23 or later
- OpenAI API key
- Weather API key (optional, uses mock data if not provided)

## Setup

1. Set your API keys:
   ```bash
   export OPENAI_API_KEY="your-openai-api-key"
   export WEATHER_API_KEY="your-weather-api-key"  # Optional
   ```

2. Run the example:
   ```bash
   go run examples/tools-chat/main.go
   ```

## Expected Output

```
=== Tool Calling Example ===
Available tools: weather, calculator, timezone