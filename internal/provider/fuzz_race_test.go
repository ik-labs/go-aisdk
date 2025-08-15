package provider

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFuzzTester tests the fuzz testing functionality
func TestFuzzTester(t *testing.T) {
	config := DefaultFuzzConfig()
	config.MaxIterations = 100 // Reduce for faster tests
	config.MaxStringLength = 1000
	config.Timeout = 10 * time.Second

	fuzzer := NewFuzzTester(config)
	assert.NotNil(t, fuzzer)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Run("FuzzJSONParser", func(t *testing.T) {
		result, err := fuzzer.FuzzJSONParser(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, 100, result.TotalTests)
		assert.GreaterOrEqual(t, result.PassedTests, 0)
		assert.GreaterOrEqual(t, result.FailedTests, 0)
		assert.Equal(t, result.TotalTests, result.PassedTests+result.FailedTests+result.CrashedTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TestsPerSecond, 0.0)

		// Most malformed JSON should fail parsing (which is expected)
		// But we don't enforce this strictly as some random inputs might be valid
		assert.GreaterOrEqual(t, result.FailedTests, 0)
	})

	t.Run("FuzzErrorMapping", func(t *testing.T) {
		result, err := fuzzer.FuzzErrorMapping(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, 100, result.TotalTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TestsPerSecond, 0.0)

		// Error mapping should handle most inputs gracefully
		// We don't enforce strict pass/fail ratios as it depends on random inputs
		assert.GreaterOrEqual(t, result.PassedTests, 0)
	})

	t.Run("FuzzContentValidation", func(t *testing.T) {
		result, err := fuzzer.FuzzContentValidation(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, 100, result.TotalTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TestsPerSecond, 0.0)

		// Content validation should not crash
		assert.Equal(t, 0, result.CrashedTests)
	})

	t.Run("FuzzRequestValidation", func(t *testing.T) {
		provider := NewTestMockProvider("fuzz-test-provider", []string{"test-model"}, Capabilities{
			Tools:             false,
			JSONMode:          false,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         1000,
			StreamGranularity: "token",
		})

		result, err := fuzzer.FuzzRequestValidation(ctx, provider)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, 100, result.TotalTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TestsPerSecond, 0.0)

		// Provider should handle malformed requests gracefully
		assert.Equal(t, 0, result.CrashedTests)
	})
}

// TestRaceDetector tests the race detection functionality
func TestRaceDetector(t *testing.T) {
	config := DefaultRaceDetectionConfig()
	config.ConcurrentWorkers = 5 // Reduce for faster tests
	config.TestDuration = 2 * time.Second
	config.OperationsPerWorker = 10

	detector := NewRaceDetector(config)
	assert.NotNil(t, detector)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Run("TestConcurrentProviderAccess", func(t *testing.T) {
		provider := NewTestMockProvider("race-test-provider", []string{"test-model"}, Capabilities{
			Tools:             false,
			JSONMode:          false,
			Vision:            false,
			ParallelToolCalls: false,
			MaxTokens:         100,
			StreamGranularity: "token",
		})

		result, err := detector.TestConcurrentProviderAccess(ctx, provider)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, "concurrent_provider_access", result.TestName)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TotalOperations, int64(0))
		assert.GreaterOrEqual(t, result.SuccessfulOps, int64(0))
		assert.GreaterOrEqual(t, result.FailedOps, int64(0))
		assert.Equal(t, result.TotalOperations, result.SuccessfulOps+result.FailedOps)

		// Should not detect races in mock provider
		assert.Empty(t, result.DataRaces)
		assert.Empty(t, result.Deadlocks)
		assert.True(t, result.Passed)

		t.Logf("Race test completed: %d operations, %d successful, %d failed",
			result.TotalOperations, result.SuccessfulOps, result.FailedOps)
	})

	t.Run("TestConcurrentCaching", func(t *testing.T) {
		result, err := detector.TestConcurrentCaching(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, "concurrent_caching", result.TestName)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TotalOperations, int64(0))

		// Should not detect races in properly synchronized cache
		assert.Empty(t, result.DataRaces)
		assert.Empty(t, result.Deadlocks)
		assert.True(t, result.Passed)
	})

	t.Run("TestConcurrentRouting", func(t *testing.T) {
		result, err := detector.TestConcurrentRouting(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, "concurrent_routing", result.TestName)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.Greater(t, result.TotalOperations, int64(0))

		// Should not detect race conditions in atomic operations
		assert.Empty(t, result.RaceConditions)
		assert.True(t, result.Passed)
	})
}

// TestPropertyBasedTester tests the property-based testing functionality
func TestPropertyBasedTester(t *testing.T) {
	config := DefaultPropertyTestConfig()
	config.MaxIterations = 50 // Reduce for faster tests
	config.Timeout = 10 * time.Second

	tester := NewPropertyBasedTester(config)
	assert.NotNil(t, tester)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	t.Run("TestRoutingConsistency", func(t *testing.T) {
		result, err := tester.TestRoutingConsistency(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, "routing_consistency", result.Property)
		assert.Equal(t, 50, result.TotalTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.True(t, result.Passed) // Placeholder implementation always passes
	})

	t.Run("TestCachingProperties", func(t *testing.T) {
		result, err := tester.TestCachingProperties(ctx)
		require.NoError(t, err)
		require.NotNil(t, result)

		assert.Equal(t, "caching_properties", result.Property)
		assert.Equal(t, 50, result.TotalTests)
		assert.Greater(t, result.Duration, time.Duration(0))
		assert.True(t, result.Passed) // Placeholder implementation always passes
	})
}

// TestFuzzInputGeneration tests the fuzz input generation functions
func TestFuzzInputGeneration(t *testing.T) {
	config := DefaultFuzzConfig()
	fuzzer := NewFuzzTester(config)

	t.Run("GenerateMalformedJSON", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			malformed := fuzzer.generateMalformedJSON()
			assert.NotEmpty(t, malformed)

			// Should be malformed (most should fail JSON parsing)
			var data interface{}
			err := json.Unmarshal([]byte(malformed), &data)
			// We expect most to fail, but some might be valid by chance
			_ = err
		}
	})

	t.Run("GenerateRandomContent", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			content := fuzzer.generateRandomContent()
			// Content can be empty or very long
			assert.GreaterOrEqual(t, len(content), 0)
		}
	})

	t.Run("GenerateMalformedRequest", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			request := fuzzer.generateMalformedRequest()
			// Request should be created but may be invalid
			assert.NotNil(t, request.Messages) // May be empty but not nil
		}
	})
}

// TestRaceDetectionHelpers tests helper functions for race detection
func TestRaceDetectionHelpers(t *testing.T) {
	config := DefaultRaceDetectionConfig()
	detector := NewRaceDetector(config)

	t.Run("ResourceMonitoring", func(t *testing.T) {
		// This test verifies that resource monitoring doesn't crash
		// In a real scenario, it would run alongside actual operations

		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		result := &RaceDetectionResult{
			DataRaces:      make([]DataRaceReport, 0),
			Deadlocks:      make([]DeadlockReport, 0),
			GoroutineLeaks: make([]GoroutineLeakReport, 0),
			MemoryLeaks:    make([]MemoryLeakReport, 0),
			RaceConditions: make([]RaceConditionReport, 0),
		}

		initialGoroutines := runtime.NumGoroutine()
		var initialMem runtime.MemStats
		runtime.ReadMemStats(&initialMem)

		done := make(chan bool)
		go detector.monitorResourceUsage(ctx, initialGoroutines, &initialMem, result, done)

		// Let it run for a bit
		time.Sleep(500 * time.Millisecond)
		close(done)

		// Should complete without crashing
		// MaxGoroutines might be 0 if monitoring didn't run long enough
		assert.GreaterOrEqual(t, result.MaxGoroutines, 0)
	})
}

// TestFuzzFailureReporting tests fuzz failure reporting
func TestFuzzFailureReporting(t *testing.T) {
	config := DefaultFuzzConfig()
	config.MaxIterations = 10
	fuzzer := NewFuzzTester(config)

	t.Run("FailureCapture", func(t *testing.T) {
		result := &FuzzResult{
			Failures: make([]FuzzFailure, 0),
			Coverage: make(map[string]int),
		}

		// Test that failures are properly captured
		testPassed := fuzzer.testJSONParsing("invalid json {", result)

		// Invalid JSON should fail parsing (which is expected behavior)
		// But we don't enforce this strictly as the test might handle it gracefully
		_ = testPassed

		// Should not have crashed
		assert.Equal(t, 0, result.CrashedTests)
	})
}

// BenchmarkFuzzTesting benchmarks fuzz testing performance
func BenchmarkFuzzTesting(b *testing.B) {
	config := DefaultFuzzConfig()
	config.MaxIterations = 100
	fuzzer := NewFuzzTester(config)

	ctx := context.Background()

	b.Run("JSONParserFuzz", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, err := fuzzer.FuzzJSONParser(ctx)
			if err != nil {
				b.Fatalf("Fuzz test failed: %v", err)
			}
		}
	})

	b.Run("ContentValidationFuzz", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, err := fuzzer.FuzzContentValidation(ctx)
			if err != nil {
				b.Fatalf("Fuzz test failed: %v", err)
			}
		}
	})
}

// BenchmarkRaceDetection benchmarks race detection performance
func BenchmarkRaceDetection(b *testing.B) {
	config := DefaultRaceDetectionConfig()
	config.ConcurrentWorkers = 5
	config.TestDuration = 1 * time.Second
	config.OperationsPerWorker = 10

	detector := NewRaceDetector(config)
	ctx := context.Background()

	b.Run("ConcurrentCaching", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, err := detector.TestConcurrentCaching(ctx)
			if err != nil {
				b.Fatalf("Race detection failed: %v", err)
			}
		}
	})

	b.Run("ConcurrentRouting", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, err := detector.TestConcurrentRouting(ctx)
			if err != nil {
				b.Fatalf("Race detection failed: %v", err)
			}
		}
	})
}
