package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/example/go-ai-sdk/internal/provider/openai"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// Get API key from environment
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable is required")
	}

	// Create OpenAI adapter
	adapter := openai.NewAdapter(openai.Config{
		APIKey: apiKey,
	})

	fmt.Printf("OpenAI Adapter: %s\n", adapter.Name())
	fmt.Printf("Supported models: %v\n", adapter.Models())
	fmt.Printf("Capabilities: %+v\n", adapter.Capabilities())

	// Example 1: Basic chat completion
	fmt.Println("\n=== Basic Chat Completion ===")
	basicChatExample(adapter)

	// Example 2: Streaming chat completion
	fmt.Println("\n=== Streaming Chat Completion ===")
	streamingChatExample(adapter)

	// Example 3: Tool calling
	fmt.Println("\n=== Tool Calling ===")
	toolCallingExample(adapter)

	// Example 4: JSON mode
	fmt.Println("\n=== JSON Mode ===")
	jsonModeExample(adapter)
}

func basicChatExample(adapter *openai.Adapter) {
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "What is the capital of France?"},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 50,
		Metadata: types.RequestMetadata{
			RequestID: "basic-example",
		},
	}

	ctx := context.Background()
	resp, err := adapter.Chat(ctx, req)
	if err != nil {
		log.Printf("Chat error: %v", err)
		return
	}

	fmt.Printf("Response ID: %s\n", resp.ID)
	fmt.Printf("Model: %s\n", resp.Model)
	fmt.Printf("Content: %s\n", resp.Messages[0].Content[0].Data)
	fmt.Printf("Tokens used: %d\n", resp.Usage.TotalTokens)
	fmt.Printf("Cost: $%.6f\n", resp.Cost.USD)
}

func streamingChatExample(adapter *openai.Adapter) {
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Count from 1 to 5, one number per line."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 50,
		Metadata: types.RequestMetadata{
			RequestID: "streaming-example",
		},
	}

	ctx := context.Background()
	stream, err := adapter.Stream(ctx, req)
	if err != nil {
		log.Printf("Stream error: %v", err)
		return
	}
	defer stream.Close()

	fmt.Print("Streaming response: ")
	for event := range stream.Events() {
		switch event.Type {
		case types.EventTypeToken:
			if tokenData, ok := event.Data.(types.TokenEvent); ok {
				fmt.Print(tokenData.Delta)
			}
		case types.EventTypeDone:
			if doneData, ok := event.Data.(types.DoneEvent); ok {
				fmt.Printf("\nTokens used: %d\n", doneData.Usage.TotalTokens)
				fmt.Printf("Cost: $%.6f\n", doneData.Cost.USD)
			}
		case types.EventTypeError:
			if errorData, ok := event.Data.(types.ErrorEvent); ok {
				fmt.Printf("\nError: %s\n", errorData.Message)
			}
		}
	}
	fmt.Println()
}

func toolCallingExample(adapter *openai.Adapter) {
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "What's the weather like in San Francisco?"},
				},
			},
		},
		Model: "gpt-4o-mini",
		Tools: []types.ToolDefinition{
			{
				Name:        "get_weather",
				Description: "Get current weather information for a location",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"location": map[string]interface{}{
							"type":        "string",
							"description": "The city and state, e.g. San Francisco, CA",
						},
						"unit": map[string]interface{}{
							"type":        "string",
							"description": "Temperature unit",
							"enum":        []string{"celsius", "fahrenheit"},
						},
					},
					"required": []string{"location"},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "tool-example",
		},
	}

	ctx := context.Background()
	resp, err := adapter.Chat(ctx, req)
	if err != nil {
		log.Printf("Tool calling error: %v", err)
		return
	}

	fmt.Printf("Response ID: %s\n", resp.ID)
	message := resp.Messages[0]

	if len(message.Content) > 0 {
		fmt.Printf("Content: %s\n", message.Content[0].Data)
	}

	if len(message.ToolCalls) > 0 {
		fmt.Printf("Tool calls:\n")
		for _, toolCall := range message.ToolCalls {
			fmt.Printf("  - %s (ID: %s)\n", toolCall.Name, toolCall.ID)
			fmt.Printf("    Arguments: %s\n", string(toolCall.Arguments))
		}
	}

	fmt.Printf("Tokens used: %d\n", resp.Usage.TotalTokens)
	fmt.Printf("Cost: $%.6f\n", resp.Cost.USD)
}

func jsonModeExample(adapter *openai.Adapter) {
	req := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "Return a JSON object with information about Paris, France. Include fields for name, country, population, and famous_landmarks (array)."},
				},
			},
		},
		Model:     "gpt-4o-mini",
		MaxTokens: 200,
		JSONMode:  true,
		Metadata: types.RequestMetadata{
			RequestID: "json-example",
		},
	}

	ctx := context.Background()
	resp, err := adapter.Chat(ctx, req)
	if err != nil {
		log.Printf("JSON mode error: %v", err)
		return
	}

	fmt.Printf("Response ID: %s\n", resp.ID)
	fmt.Printf("JSON Response:\n%s\n", resp.Messages[0].Content[0].Data)
	fmt.Printf("Tokens used: %d\n", resp.Usage.TotalTokens)
	fmt.Printf("Cost: $%.6f\n", resp.Cost.USD)
}
