# Basic Chat Example

This example demonstrates the fundamental chat completion capabilities of the Go AI SDK.

## Features Demonstrated

- **Non-streaming chat**: Simple request-response pattern
- **Streaming chat**: Real-time token-by-token responses
- **Error handling**: Proper error management and logging
- **Usage tracking**: Token counts and cost calculation
- **Event processing**: Handling different stream event types

## Prerequisites

- Go 1.23 or later
- OpenAI API key

## Setup

1. Set your OpenAI API key:
   ```bash
   export OPENAI_API_KEY="your-api-key-here"
   ```

2. Run the example:
   ```bash
   go run examples/basic-chat/main.go
   ```

## Expected Output

### Non-streaming Example
```
=== Non-streaming Chat Example ===
Model: gpt-3.5-turbo
Response: Why don't scientists trust atoms? Because they make up everything!
Usage: 15 prompt + 12 completion = 27 total tokens
Cost: $0.0001 USD
```

### Streaming Example
```
=== Streaming Chat Example ===
Streaming response:
Once upon a time, in a small art studio, there lived a robot named Canvas...
[story continues token by token]

--- Stream Complete ---
Usage: 23 prompt + 156 completion = 179 total tokens
Cost: $0.0003 USD
```

## Key Concepts

### Provider Initialization
```go
provider := openai.NewProvider(apiKey)
```

### Message Structure
```go
types.Message{
    Role: types.RoleUser,
    Content: []types.Content{
        {Type: "text", Data: "Your message here"},
    },
}
```

### Request Configuration
```go
types.ChatRequest{
    Messages:    messages,
    Model:       "gpt-3.5-turbo",
    MaxTokens:   100,
    Temperature: 0.7,
    Stream:      true, // Enable streaming
}
```

### Stream Event Handling
```go
for event := range stream.Events() {
    switch event.Type {
    case types.EventTypeToken:
        // Process tokens
    case types.EventTypeDone:
        // Handle completion
    case types.EventTypeError:
        // Handle errors
    }
}
```

## Error Handling

The example demonstrates proper error handling patterns:

- Check for API key availability
- Handle provider initialization errors
- Process stream errors
- Validate response data

## Customization

You can modify the example to:

- Use different models (gpt-4, gpt-3.5-turbo-16k, etc.)
- Adjust temperature and other parameters
- Add conversation history
- Implement custom error handling
- Add logging and metrics

## Next Steps

- Try the [tools example](../tools-chat/) for function calling
- See the [structured output example](../structured-output/) for JSON responses
- Check out the [Next.js integration](../nextjs-integration/) for web applications