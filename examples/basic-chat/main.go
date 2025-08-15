// Package main demonstrates basic chat completion using the Go AI SDK.
//
// This example shows how to:
// - Initialize a provider (OpenAI)
// - Send a simple chat message
// - Handle both streaming and non-streaming responses
// - Process different event types in streams
//
// Usage:
//
//	export OPENAI_API_KEY="your-api-key"
//	go run examples/basic-chat/main.go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/provider/openai"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// Get API key from environment
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable is required")
	}

	// Create OpenAI provider
	provider := openai.NewAdapter(openai.Config{
		APIKey: apiKey,
	})

	// Example 1: Non-streaming chat
	fmt.Println("=== Non-streaming Chat Example ===")
	if err := nonStreamingExample(provider); err != nil {
		log.Printf("Non-streaming example failed: %v", err)
	}

	fmt.Println("\n=== Streaming Chat Example ===")
	// Example 2: Streaming chat
	if err := streamingExample(provider); err != nil {
		log.Printf("Streaming example failed: %v", err)
	}
}

// nonStreamingExample demonstrates basic non-streaming chat completion
func nonStreamingExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create chat request
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello! Can you tell me a short joke?"},
				},
			},
		},
		Model:       "gpt-3.5-turbo",
		MaxTokens:   100,
		Temperature: 0.7,
	}

	// Send request
	response, err := provider.Chat(ctx, request)
	if err != nil {
		return fmt.Errorf("chat request failed: %w", err)
	}

	// Print response
	fmt.Printf("Model: %s\n", response.Model)
	fmt.Printf("Response: %s\n", response.Messages[0].Content[0].Data)
	fmt.Printf("Usage: %d prompt + %d completion = %d total tokens\n",
		response.Usage.PromptTokens,
		response.Usage.CompletionTokens,
		response.Usage.TotalTokens)
	fmt.Printf("Cost: $%.4f USD\n", response.Cost.USD)

	return nil
}

// streamingExample demonstrates streaming chat completion
func streamingExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create streaming request
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Tell me a short story about a robot learning to paint."},
				},
			},
		},
		Model:       "gpt-3.5-turbo",
		MaxTokens:   200,
		Temperature: 0.8,
		Stream:      true,
	}

	// Start streaming
	stream, err := provider.Stream(ctx, request)
	if err != nil {
		return fmt.Errorf("stream request failed: %w", err)
	}
	defer stream.Close()

	fmt.Printf("Streaming response:\n")

	// Process streaming events
	var fullResponse string
	for event := range stream.Events() {
		switch event.Type {
		case types.EventTypeToken:
			// Handle token events
			if tokenData, ok := event.Data.(types.TokenEvent); ok {
				fmt.Print(tokenData.Delta)
				fullResponse += tokenData.Delta
			}

		case types.EventTypeDone:
			// Handle completion
			if doneData, ok := event.Data.(types.DoneEvent); ok {
				fmt.Printf("\n\n--- Stream Complete ---\n")
				fmt.Printf("Usage: %d prompt + %d completion = %d total tokens\n",
					doneData.Usage.PromptTokens,
					doneData.Usage.CompletionTokens,
					doneData.Usage.TotalTokens)
				fmt.Printf("Cost: $%.4f USD\n", doneData.Cost.USD)
			}

		case types.EventTypeError:
			// Handle errors
			if errorData, ok := event.Data.(types.ErrorEvent); ok {
				return fmt.Errorf("stream error: %s (code: %s)", errorData.Message, errorData.Code)
			}

		case types.EventTypeHeartbeat:
			// Handle heartbeat (keep-alive)
			fmt.Print(".")

		default:
			fmt.Printf("\n[Received event: %s]\n", event.Type)
		}
	}

	// Check for stream errors
	if err := stream.Err(); err != nil {
		return fmt.Errorf("stream error: %w", err)
	}

	return nil
}
