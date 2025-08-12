package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

// Example of proper stream event consumption with error handling and synchronization
func main() {
	ctx := context.Background()

	// Create a stream
	config := streaming.StreamConfig{
		BufferSize: 100,
		RequestID:  "example-stream",
		Model:      "gpt-4",
		Timeout:    30 * time.Second,
	}

	stream := streaming.NewStream(ctx, config)
	writer := streaming.NewStreamWriter(stream)

	// Start producing events in a separate goroutine
	go func() {
		defer stream.Close()

		// Simulate some events
		writer.WriteToken("Hello")
		writer.WriteToken(" ")
		writer.WriteToken("World")
		writer.WriteError("test_error", "This is a test error", 0)
		writer.WriteDone(types.Usage{TotalTokens: 3}, types.Cost{USD: 0.001})
	}()

	// Consume events with proper error handling and synchronization
	consumeStreamEvents(stream)
}

// consumeStreamEvents demonstrates proper event consumption patterns
func consumeStreamEvents(stream streaming.Stream) {
	var done = make(chan struct{})
	var eventCount int

	// Start a goroutine to consume events
	go func() {
		defer close(done)

		for event := range stream.Events() {
			eventCount++

			switch event.Type {
			case types.EventTypeToken:
				tokenData, ok := event.Data.(types.TokenEvent)
				if !ok {
					fmt.Printf("Failed to parse token event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Token: %s (seq: %d)\n", tokenData.Delta, event.Seq)

			case types.EventTypeError:
				errorData, ok := event.Data.(types.ErrorEvent)
				if !ok {
					fmt.Printf("Failed to parse error event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Error: %s - %s\n", errorData.Code, errorData.Message)

			case types.EventTypeDone:
				doneData, ok := event.Data.(types.DoneEvent)
				if !ok {
					fmt.Printf("Failed to parse done event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Done: Used %d tokens, Cost: $%.4f\n",
					doneData.Usage.TotalTokens, doneData.Cost.USD)

			case types.EventTypeHeartbeat:
				heartbeatData, ok := event.Data.(types.HeartbeatEvent)
				if !ok {
					fmt.Printf("Failed to parse heartbeat event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Heartbeat: %s\n", heartbeatData.Message)

			case types.EventTypeToolCall:
				toolCallData, ok := event.Data.(types.ToolCallEvent)
				if !ok {
					fmt.Printf("Failed to parse tool call event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Tool Call: %s (%s)\n", toolCallData.Name, toolCallData.ID)

			case types.EventTypeToolResult:
				toolResultData, ok := event.Data.(types.ToolResultEvent)
				if !ok {
					fmt.Printf("Failed to parse tool result event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Tool Result: %s - %+v\n", toolResultData.ID, toolResultData.Result)

			case types.EventTypeValidationFailed:
				validationData, ok := event.Data.(types.ValidationFailedEvent)
				if !ok {
					fmt.Printf("Failed to parse validation failed event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Validation Failed: %s - %s\n", validationData.Path, validationData.Reason)

			case types.EventTypeCapabilityDowngrade:
				downgradeData, ok := event.Data.(types.CapabilityDowngradeEvent)
				if !ok {
					fmt.Printf("Failed to parse capability downgrade event data: %+v\n", event.Data)
					continue
				}
				fmt.Printf("Capability Downgrade: %s - %s\n",
					downgradeData.Capability, downgradeData.Reason)

			default:
				fmt.Printf("Unknown event type: %s\n", event.Type)
			}
		}

		fmt.Printf("Processed %d events\n", eventCount)
	}()

	// Wait for all events to be processed with timeout
	select {
	case <-done:
		fmt.Println("All events processed successfully")
	case <-time.After(5 * time.Second):
		fmt.Println("Timeout waiting for events to be processed")
	}
}

// eventProcessor handles structured event processing
type eventProcessor struct {
	tokenCount     int
	errorCount     int
	heartbeatCount int
	done           bool
}

// Alternative pattern using a more structured approach
func consumeStreamEventsStructured(stream streaming.Stream) error {
	processor := &eventProcessor{}
	processingDone := make(chan error, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				processingDone <- fmt.Errorf("panic in event processing: %v", r)
				return
			}
			processingDone <- nil
		}()

		for event := range stream.Events() {
			if err := processor.processEvent(event); err != nil {
				log.Printf("Error processing event: %v", err)
				// Continue processing other events instead of failing completely
			}

			if processor.done {
				break
			}
		}
	}()

	// Wait for processing to complete
	select {
	case err := <-processingDone:
		if err != nil {
			return fmt.Errorf("event processing failed: %w", err)
		}
		fmt.Printf("Processing complete: %d tokens, %d errors, %d heartbeats\n",
			processor.tokenCount, processor.errorCount, processor.heartbeatCount)
		return nil
	case <-time.After(10 * time.Second):
		return fmt.Errorf("timeout waiting for event processing to complete")
	}
}

func (p *eventProcessor) processEvent(event types.StreamEvent) error {
	switch event.Type {
	case types.EventTypeToken:
		tokenData, ok := event.Data.(types.TokenEvent)
		if !ok {
			return fmt.Errorf("invalid token event data: %T", event.Data)
		}
		p.tokenCount++
		fmt.Printf("Token: %s\n", tokenData.Delta)

	case types.EventTypeError:
		errorData, ok := event.Data.(types.ErrorEvent)
		if !ok {
			return fmt.Errorf("invalid error event data: %T", event.Data)
		}
		p.errorCount++
		fmt.Printf("Error: %s\n", errorData.Message)

	case types.EventTypeHeartbeat:
		heartbeatData, ok := event.Data.(types.HeartbeatEvent)
		if !ok {
			return fmt.Errorf("invalid heartbeat event data: %T", event.Data)
		}
		p.heartbeatCount++
		fmt.Printf("Heartbeat: %s\n", heartbeatData.Message)

	case types.EventTypeDone:
		_, ok := event.Data.(types.DoneEvent)
		if !ok {
			return fmt.Errorf("invalid done event data: %T", event.Data)
		}
		p.done = true
		fmt.Println("Stream completed")

	default:
		return fmt.Errorf("unknown event type: %s", event.Type)
	}

	return nil
}
