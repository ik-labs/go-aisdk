package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// Example 1: Basic stream manager usage
	fmt.Println("=== Stream Manager Example ===")
	streamManagerExample()

	// Example 2: Backpressure management
	fmt.Println("\n=== Backpressure Management Example ===")
	backpressureExample()

	// Example 3: Resource monitoring
	fmt.Println("\n=== Resource Monitoring Example ===")
	resourceMonitoringExample()

	// Example 4: HTTP server integration
	fmt.Println("\n=== HTTP Server Integration Example ===")
	httpServerExample()
}

func streamManagerExample() {
	// Configure stream manager with limits
	config := streaming.StreamManagerConfig{
		MaxConcurrentStreams: 3,
		QueueSize:            5,
		HeartbeatInterval:    2 * time.Second,
	}

	manager := streaming.NewStreamManager(config)
	defer manager.Close()

	ctx := context.Background()

	// Create multiple streams with timeout to avoid hanging
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var streams []streaming.Stream
	for i := 0; i < 5; i++ {
		streamConfig := streaming.StreamConfig{
			BufferSize: 10,
			RequestID:  fmt.Sprintf("example-stream-%d", i+1),
			Model:      "gpt-4",
		}

		stream, err := manager.CreateStream(ctx, streamConfig)
		if err != nil {
			fmt.Printf("Failed to create stream %d: %v\n", i+1, err)
			continue
		}

		streams = append(streams, stream)
		fmt.Printf("Created stream %d (ID: %s)\n", i+1, stream.RequestID())

		// Use the stream briefly
		writer := streaming.NewStreamWriter(stream)
		writer.WriteToken(fmt.Sprintf("Hello from stream %d", i+1))

		// Close some streams early to demonstrate queue processing
		if i < 2 {
			go func(s streaming.Stream, id int) {
				time.Sleep(200 * time.Millisecond)
				fmt.Printf("Closing stream %d early\n", id+1)
				s.Close()
			}(stream, i)
		}
	}

	// Show stats
	stats := manager.GetStats()
	fmt.Printf("Manager Stats: Active=%d, Max=%d, Queued=%d\n",
		stats.ActiveStreams, stats.MaxStreams, stats.QueuedRequests)

	// Clean up
	for _, stream := range streams {
		stream.Close()
	}

	time.Sleep(100 * time.Millisecond) // Allow cleanup
	stats = manager.GetStats()
	fmt.Printf("After cleanup: Active=%d\n", stats.ActiveStreams)
}

func backpressureExample() {
	// Configure backpressure manager
	config := streaming.BackpressureConfig{
		StreamManager: streaming.StreamManagerConfig{
			MaxConcurrentStreams: 2,
			QueueSize:            3,
			HeartbeatInterval:    1 * time.Second,
		},
		ResourceMonitor: streaming.ResourceMonitorConfig{
			MaxMemoryMB:        50, // Low limit to trigger throttling
			MaxGoroutines:      20, // Low limit to trigger throttling
			CheckInterval:      100 * time.Millisecond,
			MemoryThreshold:    0.7, // 70%
			GoroutineThreshold: 0.7, // 70%
		},
		ThrottleEnabled: true,
	}

	manager := streaming.NewBackpressureManager(config)
	defer manager.Close()

	ctx := context.Background()

	// Try to create many streams concurrently
	numWorkers := 10
	var wg sync.WaitGroup
	successCount := 0
	throttleCount := 0

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			streamConfig := streaming.StreamConfig{
				BufferSize: 10,
				RequestID:  fmt.Sprintf("backpressure-stream-%d", workerID),
				Model:      "gpt-3.5-turbo",
			}

			stream, err := manager.CreateStream(ctx, streamConfig)
			if err != nil {
				if err.Error() == "resource pressure: throttling new streams" {
					throttleCount++
					fmt.Printf("Worker %d: Throttled due to resource pressure\n", workerID)
				} else {
					fmt.Printf("Worker %d: Failed to create stream: %v\n", workerID, err)
				}
				return
			}

			successCount++
			fmt.Printf("Worker %d: Successfully created stream\n", workerID)

			// Use the stream briefly
			writer := streaming.NewStreamWriter(stream)
			writer.WriteToken(fmt.Sprintf("Message from worker %d", workerID))

			// Close after a delay
			time.Sleep(100 * time.Millisecond)
			stream.Close()
		}(i)
	}

	wg.Wait()

	// Show final stats
	stats := manager.GetStats()
	fmt.Printf("Results: Success=%d, Throttled=%d\n", successCount, throttleCount)
	fmt.Printf("Final Stats: Active=%d, Memory=%.1f%%, Goroutines=%.1f%%\n",
		stats.StreamStats.ActiveStreams,
		stats.ResourceMetrics.MemoryUtilization*100,
		stats.ResourceMetrics.GoroutineUtilization*100)
}

func resourceMonitoringExample() {
	// Configure resource monitor
	config := streaming.ResourceMonitorConfig{
		MaxMemoryMB:        100,
		MaxGoroutines:      50,
		CheckInterval:      200 * time.Millisecond,
		MemoryThreshold:    0.8,
		GoroutineThreshold: 0.8,
	}

	monitor := streaming.NewResourceMonitor(config)

	// Add callback for resource pressure
	alertCount := 0
	monitor.AddCallback(func(metrics streaming.ResourceMetrics, exceeded []string) {
		alertCount++
		fmt.Printf("Resource Alert #%d: %v exceeded (Memory: %.1f%%, Goroutines: %.1f%%)\n",
			alertCount, exceeded,
			metrics.MemoryUtilization*100,
			metrics.GoroutineUtilization*100)
	})

	// Monitor for a short period
	fmt.Println("Monitoring resources for 1 second...")
	time.Sleep(1 * time.Second)

	// Get final metrics
	metrics := monitor.GetMetrics()
	fmt.Printf("Final Metrics: Memory=%dMB (%.1f%%), Goroutines=%d (%.1f%%)\n",
		metrics.MemoryUsageMB, metrics.MemoryUtilization*100,
		metrics.GoroutineCount, metrics.GoroutineUtilization*100)

	shouldThrottle := monitor.ShouldThrottle()
	fmt.Printf("Should throttle: %v\n", shouldThrottle)

	if alertCount > 0 {
		fmt.Printf("Total resource alerts: %d\n", alertCount)
	} else {
		fmt.Println("No resource alerts during monitoring period")
	}
}

// Example of integrating with HTTP server
func httpServerExample() {
	// This would be used in a real HTTP server
	config := streaming.BackpressureConfig{
		StreamManager: streaming.StreamManagerConfig{
			MaxConcurrentStreams: 100,
			QueueSize:            200,
			HeartbeatInterval:    20 * time.Second,
		},
		ResourceMonitor: streaming.ResourceMonitorConfig{
			MaxMemoryMB:        512,
			MaxGoroutines:      1000,
			CheckInterval:      5 * time.Second,
			MemoryThreshold:    0.8,
			GoroutineThreshold: 0.8,
		},
		ThrottleEnabled: true,
	}

	manager := streaming.NewBackpressureManager(config)
	defer manager.Close()

	// Example HTTP handler (pseudo-code)
	handleStream := func(requestID string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		streamConfig := streaming.StreamConfig{
			BufferSize: 50,
			RequestID:  requestID,
			Model:      "gpt-4",
			Timeout:    30 * time.Second,
		}

		stream, err := manager.CreateStream(ctx, streamConfig)
		if err != nil {
			return fmt.Errorf("failed to create stream: %w", err)
		}
		defer stream.Close()

		// Use the stream for AI processing
		writer := streaming.NewStreamWriter(stream)
		writer.WriteToken("Processing your request...")
		writer.WriteDone(types.Usage{TotalTokens: 10}, types.Cost{USD: 0.001})

		return nil
	}

	// Simulate handling a request
	if err := handleStream("http-example-123"); err != nil {
		log.Printf("Request failed: %v", err)
	} else {
		fmt.Println("HTTP request processed successfully")
	}

	// Show server stats
	stats := manager.GetStats()
	fmt.Printf("Server Stats: Active=%d/%d streams, Queue=%d/%d, Memory=%.1f%%, Goroutines=%.1f%%\n",
		stats.StreamStats.ActiveStreams, stats.StreamStats.MaxStreams,
		stats.StreamStats.QueuedRequests, stats.StreamStats.QueueCapacity,
		stats.ResourceMetrics.MemoryUtilization*100,
		stats.ResourceMetrics.GoroutineUtilization*100)
}
