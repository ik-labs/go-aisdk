package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// Example 1: Basic stream usage
	fmt.Println("=== Basic Stream Example ===")
	basicStreamExample()

	// Example 2: SSE HTTP handler
	fmt.Println("\n=== SSE HTTP Handler Example ===")
	sseHandlerExample()
}

func basicStreamExample() {
	ctx := context.Background()
	config := streaming.StreamConfig{
		BufferSize: 10,
		RequestID:  "example-request-123",
		Model:      "gpt-4",
		Timeout:    30 * time.Second,
	}

	// Create a new stream
	stream := streaming.NewStream(ctx, config)
	writer := streaming.NewStreamWriter(stream)

	// Start a goroutine to consume events
	go func() {
		for event := range stream.Events() {
			switch event.Type {
			case types.EventTypeToken:
				if tokenData, ok := event.Data.(types.TokenEvent); ok {
					fmt.Printf("Token: %s (seq: %d)\n", tokenData.Delta, event.Seq)
				}
			case types.EventTypeToolCall:
				if toolData, ok := event.Data.(types.ToolCallEvent); ok {
					fmt.Printf("Tool Call: %s with args: %v\n", toolData.Name, toolData.Args)
				}
			case types.EventTypeError:
				if errorData, ok := event.Data.(types.ErrorEvent); ok {
					fmt.Printf("Error: %s - %s\n", errorData.Code, errorData.Message)
				}
			case types.EventTypeDone:
				if doneData, ok := event.Data.(types.DoneEvent); ok {
					fmt.Printf("Done: %d tokens, cost: $%.4f\n",
						doneData.Usage.TotalTokens, doneData.Cost.USD)
				}
				return
			}
		}
	}()

	// Simulate streaming AI response
	writer.WriteToken("Hello")
	writer.WriteToken(" there!")
	writer.WriteToken(" How")
	writer.WriteToken(" can")
	writer.WriteToken(" I")
	writer.WriteToken(" help")
	writer.WriteToken(" you?")

	// Simulate a tool call
	writer.WriteToolCall("search_1", "web_search", map[string]interface{}{
		"query": "Go programming language",
	})

	writer.WriteToolResult("search_1", map[string]interface{}{
		"results": []string{"Go is a programming language developed by Google"},
	})

	// Create a done channel for proper synchronization
	done := make(chan struct{})

	// Process events in a separate goroutine
	go func() {
		defer close(done)
		eventCount := 0
		for event := range stream.Events() {
			eventCount++
			switch event.Type {
			case types.EventTypeToken:
				if tokenData, ok := event.Data.(types.TokenEvent); ok {
					fmt.Printf("Token: %s (seq: %d)\n", tokenData.Delta, event.Seq)
				}
			case types.EventTypeToolCall:
				if toolData, ok := event.Data.(types.ToolCallEvent); ok {
					fmt.Printf("Tool Call: %s with args: %v\n", toolData.Name, toolData.Args)
				}
			case types.EventTypeToolResult:
				if resultData, ok := event.Data.(types.ToolResultEvent); ok {
					fmt.Printf("Tool Result: %v\n", resultData.Result)
				}
			case types.EventTypeDone:
				if doneData, ok := event.Data.(types.DoneEvent); ok {
					fmt.Printf("Done: %d tokens, cost: $%.4f\n",
						doneData.Usage.TotalTokens, doneData.Cost.USD)
				}
				return // Stream is complete
			case types.EventTypeError:
				if errorData, ok := event.Data.(types.ErrorEvent); ok {
					fmt.Printf("Error: %s - %s\n", errorData.Code, errorData.Message)
				}
			}
		}
	}()

	// Finish the stream
	writer.WriteDone(types.Usage{
		PromptTokens:     10,
		CompletionTokens: 15,
		TotalTokens:      25,
	}, types.Cost{
		USD:       0.0025,
		Estimated: false,
		Version:   "v1",
	})

	// Wait for event processing to complete or timeout
	select {
	case <-done:
		// Event processing completed
	case <-time.After(1 * time.Second):
		// Timeout - close anyway
		fmt.Println("Timeout waiting for events to complete")
	}

	stream.Close()
}

func sseHandlerExample() {
	// Create an SSE handler
	handler := streaming.SSEHandler(func(ctx context.Context, req *http.Request) (streaming.Stream, error) {
		config := streaming.StreamConfig{
			BufferSize: 20,
			RequestID:  "sse-example-456",
			Model:      "gpt-3.5-turbo",
		}

		stream := streaming.NewStream(ctx, config)
		writer := streaming.NewStreamWriter(stream)

		// Simulate streaming response in a goroutine
		go func() {
			defer stream.Close()

			// Simulate typing delay
			tokens := []string{"The", " weather", " today", " is", " sunny", " and", " warm."}
			for _, token := range tokens {
				// Check context before processing delay
				select {
				case <-ctx.Done():
					writer.WriteError("cancelled", "Request cancelled", 0)
					return
				case <-time.After(100 * time.Millisecond):
					// Continue with processing
				}

				// Write the token
				if err := writer.WriteToken(token); err != nil {
					// Propagate the error properly
					writer.WriteError("write_failed", fmt.Sprintf("Failed to write token: %v", err), 0)
					return
				}
			}

			// Finish with done event
			writer.WriteDone(types.Usage{
				PromptTokens:     5,
				CompletionTokens: 7,
				TotalTokens:      12,
			}, types.Cost{
				USD:       0.0012,
				Estimated: true,
				Version:   "v1",
			})
		}()

		return stream, nil
	})

	// Start HTTP server
	http.HandleFunc("/stream", handler)

	fmt.Println("SSE server starting on :8080")
	fmt.Println("Try: curl -N http://localhost:8080/stream")
	fmt.Println("Or open http://localhost:8080/stream in your browser")

	// In a real application, you would call:
	// log.Fatal(http.ListenAndServe(":8080", nil))

	// For this example, we'll just show that the handler was created
	fmt.Println("Handler created successfully!")
}
