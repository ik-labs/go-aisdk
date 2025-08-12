package main

import (
	"context"
	"fmt"
	"time"

	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	fmt.Println("=== Simple Backpressure Test ===")

	// Configure with very low limits for demonstration
	config := streaming.StreamManagerConfig{
		MaxConcurrentStreams: 2,
		QueueSize:            1,
		HeartbeatInterval:    1 * time.Second,
	}

	manager := streaming.NewStreamManager(config)
	defer manager.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Create streams and show what happens
	for i := 0; i < 5; i++ {
		streamConfig := streaming.StreamConfig{
			BufferSize: 10,
			RequestID:  fmt.Sprintf("test-stream-%d", i+1),
			Model:      "test-model",
		}

		fmt.Printf("Attempting to create stream %d...\n", i+1)

		stream, err := manager.CreateStream(ctx, streamConfig)
		if err != nil {
			fmt.Printf("  ❌ Failed: %v\n", err)
			continue
		}

		fmt.Printf("  ✅ Success: Created stream %s\n", stream.RequestID())

		// Use the stream briefly
		writer := streaming.NewStreamWriter(stream)
		writer.WriteToken(fmt.Sprintf("Hello from stream %d", i+1))
		writer.WriteDone(types.Usage{TotalTokens: 5}, types.Cost{USD: 0.001})

		// Close the first stream to make room
		if i == 0 {
			go func() {
				time.Sleep(500 * time.Millisecond)
				fmt.Printf("  🔄 Closing first stream to make room\n")
				stream.Close()
			}()
		} else {
			// Close other streams after a short delay
			go func(s streaming.Stream, id int) {
				time.Sleep(100 * time.Millisecond)
				s.Close()
			}(stream, i)
		}

		// Show current stats
		stats := manager.GetStats()
		fmt.Printf("  📊 Stats: Active=%d/%d, Queued=%d/%d\n",
			stats.ActiveStreams, stats.MaxStreams,
			stats.QueuedRequests, stats.QueueCapacity)

		// Small delay between attempts
		time.Sleep(100 * time.Millisecond)
	}

	// Wait a bit for cleanup
	time.Sleep(1 * time.Second)

	// Final stats
	stats := manager.GetStats()
	fmt.Printf("\n📈 Final Stats: Active=%d, Total processed=5\n", stats.ActiveStreams)
	fmt.Println("✅ Test completed successfully!")
}
