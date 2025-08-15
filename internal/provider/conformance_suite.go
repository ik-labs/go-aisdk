package provider

import (
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// CreateConformanceTestSuite creates the standard conformance test suite
func CreateConformanceTestSuite() ConformanceSuite {
	return ConformanceSuite{
		Name:        "Standard Conformance Suite",
		Version:     "1.0.0",
		Description: "Comprehensive conformance tests for AI provider adapters",
		Tests: []ConformanceTest{
			// Basic functionality tests
			createBasicChatTest(),
			createStreamingChatTest(),
			createSystemMessageTest(),

			// Tool calling tests
			createToolCallingTest(),
			createMultipleToolsTest(),
			createToolErrorHandlingTest(),

			// Structured output tests
			createJSONModeTest(),
			createStructuredOutputTest(),

			// Error handling tests
			createInvalidModelTest(),
			createInvalidParametersTest(),
			createTimeoutTest(),

			// Streaming stability tests
			createStreamCancellationTest(),
			createStreamBackpressureTest(),
			createStreamBurstTest(),

			// Performance tests
			createLatencyTest(),
			createThroughputTest(),

			// Edge case tests
			createEmptyMessageTest(),
			createLargeMessageTest(),
			createUnicodeTest(),
		},
	}
}

// createBasicChatTest creates a basic chat completion test
func createBasicChatTest() ConformanceTest {
	return ConformanceTest{
		Name:        "basic_chat_completion",
		Description: "Test basic chat completion functionality",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Say 'Hello, World!' exactly as written."},
					},
				},
			},
			Model:       "default",
			MaxTokens:   20,
			Temperature: 0.1,
			Stream:      false,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-basic-chat",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 5, Max: 25},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			ContentValidation: ContentValidator{
				MinLength:     5,
				MaxLength:     100,
				RequiredWords: []string{"Hello"},
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 50.0,
			CostPercent:       100.0,
			LatencyPercent:    200.0,
			MaxLatency:        10 * time.Second,
		},
		Timeout: 30 * time.Second,
		Tags:    []string{"basic", "chat", "completion"},
	}
}

// createStreamingChatTest creates a streaming chat test
func createStreamingChatTest() ConformanceTest {
	return ConformanceTest{
		Name:        "streaming_chat_completion",
		Description: "Test streaming chat completion with proper event ordering",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Count from 1 to 5, one number per line."},
					},
				},
			},
			Model:       "default",
			MaxTokens:   50,
			Temperature: 0.1,
			Stream:      true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-streaming-chat",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 10, Max: 60},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			RequiredEvents: []types.EventType{
				types.EventTypeToken,
				types.EventTypeDone,
			},
			ContentValidation: ContentValidator{
				MinLength: 5,
				MaxLength: 200,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       200.0,
			LatencyPercent:    300.0,
			MaxLatency:        15 * time.Second,
		},
		Timeout: 45 * time.Second,
		Tags:    []string{"streaming", "chat", "events"},
	}
}

// createSystemMessageTest creates a system message handling test
func createSystemMessageTest() ConformanceTest {
	return ConformanceTest{
		Name:        "system_message_handling",
		Description: "Test proper handling of system messages",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleSystem,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "You are a helpful assistant that always responds with exactly 'SYSTEM_TEST_RESPONSE'."},
					},
				},
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Hello"},
					},
				},
			},
			Model:       "default",
			MaxTokens:   20,
			Temperature: 0.0,
			Stream:      false,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-system-message",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 3, Max: 30},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			ContentValidation: ContentValidator{
				MinLength: 5,
				MaxLength: 100,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       200.0,
			LatencyPercent:    200.0,
			MaxLatency:        15 * time.Second,
		},
		Timeout: 30 * time.Second,
		Tags:    []string{"system", "message", "instruction"},
	}
}

// createToolCallingTest creates a tool calling test
func createToolCallingTest() ConformanceTest {
	return ConformanceTest{
		Name:        "tool_calling_basic",
		Description: "Test basic tool calling functionality",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "What's the weather like in San Francisco?"},
					},
				},
			},
			Model: "default",
			Tools: []types.ToolDefinition{
				{
					Name:        "get_weather",
					Description: "Get current weather information for a location",
					Schema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"location": map[string]interface{}{
								"type":        "string",
								"description": "The city and state/country",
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
			MaxTokens: 200,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-tool-calling",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 10, Max: 250},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.02},
			ContentValidation: ContentValidator{
				MinLength: 0, // Tool calls might have minimal content
				MaxLength: 1000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 200.0,
			CostPercent:       300.0,
			LatencyPercent:    400.0,
			MaxLatency:        30 * time.Second,
		},
		Timeout: 60 * time.Second,
		Tags:    []string{"tools", "function_calling"},
	}
}

// createMultipleToolsTest creates a test with multiple tools
func createMultipleToolsTest() ConformanceTest {
	return ConformanceTest{
		Name:        "multiple_tools_available",
		Description: "Test handling of multiple available tools",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Calculate 15 * 23 and then get the weather for the result as a city code."},
					},
				},
			},
			Model: "default",
			Tools: []types.ToolDefinition{
				{
					Name:        "calculate",
					Description: "Perform mathematical calculations",
					Schema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"expression": map[string]interface{}{
								"type":        "string",
								"description": "Mathematical expression to evaluate",
							},
						},
						"required": []string{"expression"},
					},
				},
				{
					Name:        "get_weather",
					Description: "Get weather for a location",
					Schema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"location": map[string]interface{}{
								"type":        "string",
								"description": "Location identifier",
							},
						},
						"required": []string{"location"},
					},
				},
			},
			MaxTokens: 300,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-multiple-tools",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 20, Max: 350},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.03},
			ContentValidation: ContentValidator{
				MinLength: 0,
				MaxLength: 2000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 300.0,
			CostPercent:       400.0,
			LatencyPercent:    500.0,
			MaxLatency:        60 * time.Second,
		},
		Timeout: 90 * time.Second,
		Tags:    []string{"tools", "multiple", "complex"},
	}
}

// createToolErrorHandlingTest creates a tool error handling test
func createToolErrorHandlingTest() ConformanceTest {
	return ConformanceTest{
		Name:        "tool_error_handling",
		Description: "Test handling of invalid tool schemas",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Use the broken tool."},
					},
				},
			},
			Model: "default",
			Tools: []types.ToolDefinition{
				{
					Name:        "broken_tool",
					Description: "A tool with invalid schema",
					Schema: map[string]interface{}{
						"type": "invalid_type", // Invalid schema
						"properties": map[string]interface{}{
							"param": "not_an_object", // Invalid property definition
						},
					},
				},
			},
			MaxTokens: 100,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-tool-error",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 5, Max: 150},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			ContentValidation: ContentValidator{
				MinLength: 0,
				MaxLength: 500,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 200.0,
			CostPercent:       300.0,
			LatencyPercent:    300.0,
			MaxLatency:        30 * time.Second,
		},
		Timeout: 45 * time.Second,
		Tags:    []string{"tools", "error_handling", "validation"},
	}
}

// createJSONModeTest creates a JSON mode test
func createJSONModeTest() ConformanceTest {
	return ConformanceTest{
		Name:        "json_mode_response",
		Description: "Test JSON mode response format",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Return a JSON object with fields 'greeting' containing 'Hello' and 'number' containing 42."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 100,
			JSONMode:  true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-json-mode",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 10, Max: 120},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			ContentValidation: ContentValidator{
				MinLength:  10,
				MaxLength:  300,
				JSONSchema: "object", // Validate as JSON object
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       200.0,
			LatencyPercent:    200.0,
			MaxLatency:        20 * time.Second,
		},
		Timeout: 45 * time.Second,
		Tags:    []string{"json_mode", "structured_output"},
	}
}

// createStructuredOutputTest creates a structured output test
func createStructuredOutputTest() ConformanceTest {
	return ConformanceTest{
		Name:        "structured_output_validation",
		Description: "Test structured output with schema validation",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Generate a person profile with name, age, and city."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 150,
			ResponseFormat: map[string]interface{}{
				"type": "json_schema",
				"json_schema": map[string]interface{}{
					"name": "person_profile",
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"name": map[string]interface{}{"type": "string"},
							"age":  map[string]interface{}{"type": "integer"},
							"city": map[string]interface{}{"type": "string"},
						},
						"required": []string{"name", "age", "city"},
					},
				},
			},
			Metadata: types.RequestMetadata{
				RequestID: "conformance-structured-output",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 15, Max: 180},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.02},
			ContentValidation: ContentValidator{
				MinLength:  20,
				MaxLength:  400,
				JSONSchema: "object",
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 150.0,
			CostPercent:       250.0,
			LatencyPercent:    300.0,
			MaxLatency:        30 * time.Second,
		},
		Timeout: 60 * time.Second,
		Tags:    []string{"structured_output", "schema", "validation"},
	}
}

// createInvalidModelTest creates an invalid model test
func createInvalidModelTest() ConformanceTest {
	return ConformanceTest{
		Name:        "invalid_model_error",
		Description: "Test error handling for invalid model names",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Hello"},
					},
				},
			},
			Model: "nonexistent-model-12345",
			Metadata: types.RequestMetadata{
				RequestID: "conformance-invalid-model",
			},
		},
		Golden: GoldenResponse{
			ErrorExpected:     true,
			ExpectedErrorCode: types.ErrInvalidParams,
		},
		Tolerances: ValidationTolerance{
			MaxLatency: 10 * time.Second,
		},
		Timeout: 20 * time.Second,
		Tags:    []string{"error_handling", "validation", "model"},
	}
}

// createInvalidParametersTest creates an invalid parameters test
func createInvalidParametersTest() ConformanceTest {
	return ConformanceTest{
		Name:        "invalid_parameters_error",
		Description: "Test error handling for invalid parameters",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Hello"},
					},
				},
			},
			Model:       "default",
			MaxTokens:   -1,  // Invalid negative value
			Temperature: 2.5, // Invalid temperature > 2.0
			TopP:        1.5, // Invalid top_p > 1.0
			Metadata: types.RequestMetadata{
				RequestID: "conformance-invalid-params",
			},
		},
		Golden: GoldenResponse{
			ErrorExpected:     true,
			ExpectedErrorCode: types.ErrInvalidParams,
		},
		Tolerances: ValidationTolerance{
			MaxLatency: 5 * time.Second,
		},
		Timeout: 15 * time.Second,
		Tags:    []string{"error_handling", "validation", "parameters"},
	}
}

// createTimeoutTest creates a timeout test
func createTimeoutTest() ConformanceTest {
	return ConformanceTest{
		Name:        "request_timeout_handling",
		Description: "Test timeout handling for long requests",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Write a very long story with at least 1000 words about space exploration."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 2000,
			Timeout:   1 * time.Second, // Very short timeout
			Metadata: types.RequestMetadata{
				RequestID: "conformance-timeout",
			},
		},
		Golden: GoldenResponse{
			ErrorExpected:     true,
			ExpectedErrorCode: types.ErrTimeout,
		},
		Tolerances: ValidationTolerance{
			MaxLatency: 5 * time.Second,
		},
		Timeout: 10 * time.Second,
		Tags:    []string{"error_handling", "timeout", "resilience"},
	}
}

// createStreamCancellationTest creates a stream cancellation test
func createStreamCancellationTest() ConformanceTest {
	return ConformanceTest{
		Name:        "stream_cancellation",
		Description: "Test proper stream cancellation behavior",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Write a long story about dragons and knights."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 1000,
			Stream:    true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-stream-cancel",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 0, Max: 1200}, // May be cancelled early
			ExpectedCost:   CostRange{MinUSD: 0.0, MaxUSD: 0.1},
			RequiredEvents: []types.EventType{
				types.EventTypeToken, // Should get at least some tokens before cancel
			},
			ContentValidation: ContentValidator{
				MinLength: 0,
				MaxLength: 5000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 1000.0, // Very lenient due to cancellation
			CostPercent:       1000.0,
			LatencyPercent:    500.0,
			MaxLatency:        10 * time.Second,
		},
		Timeout: 15 * time.Second,
		Tags:    []string{"streaming", "cancellation", "resilience"},
	}
}

// createStreamBackpressureTest creates a backpressure test
func createStreamBackpressureTest() ConformanceTest {
	return ConformanceTest{
		Name:        "stream_backpressure_handling",
		Description: "Test stream backpressure and overflow handling",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Generate 100 random words separated by spaces."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 500,
			Stream:    true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-backpressure",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 50, Max: 600},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.05},
			RequiredEvents: []types.EventType{
				types.EventTypeToken,
				types.EventTypeDone,
			},
			ContentValidation: ContentValidator{
				MinLength: 50,
				MaxLength: 3000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 200.0,
			CostPercent:       300.0,
			LatencyPercent:    400.0,
			MaxLatency:        45 * time.Second,
		},
		Timeout: 60 * time.Second,
		Tags:    []string{"streaming", "backpressure", "performance"},
	}
}

// createStreamBurstTest creates a burst test
func createStreamBurstTest() ConformanceTest {
	return ConformanceTest{
		Name:        "stream_burst_stability",
		Description: "Test stream stability under burst conditions",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "List numbers from 1 to 50, one per line."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 200,
			Stream:    true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-burst",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 50, Max: 250},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.02},
			RequiredEvents: []types.EventType{
				types.EventTypeToken,
				types.EventTypeDone,
			},
			ContentValidation: ContentValidator{
				MinLength: 50,
				MaxLength: 1000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 150.0,
			CostPercent:       200.0,
			LatencyPercent:    300.0,
			MaxLatency:        30 * time.Second,
		},
		Timeout: 45 * time.Second,
		Tags:    []string{"streaming", "burst", "stability"},
	}
}

// createLatencyTest creates a latency performance test
func createLatencyTest() ConformanceTest {
	return ConformanceTest{
		Name:        "first_token_latency",
		Description: "Test first token latency performance",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Say hello."},
					},
				},
			},
			Model:       "default",
			MaxTokens:   10,
			Temperature: 0.1,
			Stream:      true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-latency",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens:  TokenRange{Min: 2, Max: 15},
			ExpectedCost:    CostRange{MinUSD: 0.0001, MaxUSD: 0.001},
			ExpectedLatency: 300 * time.Millisecond, // Target first token latency
			RequiredEvents: []types.EventType{
				types.EventTypeToken,
				types.EventTypeDone,
			},
			ContentValidation: ContentValidator{
				MinLength: 2,
				MaxLength: 50,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       200.0,
			LatencyPercent:    200.0, // Allow up to 600ms for first token
			MaxLatency:        2 * time.Second,
		},
		Timeout: 10 * time.Second,
		Tags:    []string{"performance", "latency", "streaming"},
	}
}

// createThroughputTest creates a throughput test
func createThroughputTest() ConformanceTest {
	return ConformanceTest{
		Name:        "throughput_performance",
		Description: "Test overall throughput performance",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Write a 200-word summary of artificial intelligence."},
					},
				},
			},
			Model:     "default",
			MaxTokens: 300,
			Stream:    true,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-throughput",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens:  TokenRange{Min: 150, Max: 350},
			ExpectedCost:    CostRange{MinUSD: 0.001, MaxUSD: 0.03},
			ExpectedLatency: 1500 * time.Millisecond, // Target p95 latency
			RequiredEvents: []types.EventType{
				types.EventTypeToken,
				types.EventTypeDone,
			},
			ContentValidation: ContentValidator{
				MinLength: 100,
				MaxLength: 2000,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 100.0,
			CostPercent:       200.0,
			LatencyPercent:    100.0, // Allow up to 3s for p95
			MaxLatency:        10 * time.Second,
		},
		Timeout: 30 * time.Second,
		Tags:    []string{"performance", "throughput", "latency"},
	}
}

// createEmptyMessageTest creates an empty message test
func createEmptyMessageTest() ConformanceTest {
	return ConformanceTest{
		Name:        "empty_message_handling",
		Description: "Test handling of empty or whitespace-only messages",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "   "},
					},
				},
			},
			Model: "default",
			Metadata: types.RequestMetadata{
				RequestID: "conformance-empty-message",
			},
		},
		Golden: GoldenResponse{
			ErrorExpected:     true,
			ExpectedErrorCode: types.ErrInvalidParams,
		},
		Tolerances: ValidationTolerance{
			MaxLatency: 5 * time.Second,
		},
		Timeout: 15 * time.Second,
		Tags:    []string{"edge_case", "validation", "empty"},
	}
}

// createLargeMessageTest creates a large message test
func createLargeMessageTest() ConformanceTest {
	return ConformanceTest{
		Name:        "large_message_handling",
		Description: "Test handling of large input messages",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: generateLargeText(10000)}, // 10KB message
					},
				},
			},
			Model:     "default",
			MaxTokens: 100,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-large-message",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 10, Max: 120},
			ExpectedCost:   CostRange{MinUSD: 0.001, MaxUSD: 0.1},
			ContentValidation: ContentValidator{
				MinLength: 5,
				MaxLength: 500,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 200.0,
			CostPercent:       500.0,
			LatencyPercent:    400.0,
			MaxLatency:        60 * time.Second,
		},
		Timeout: 90 * time.Second,
		Tags:    []string{"edge_case", "large_input", "performance"},
	}
}

// createUnicodeTest creates a Unicode handling test
func createUnicodeTest() ConformanceTest {
	return ConformanceTest{
		Name:        "unicode_handling",
		Description: "Test proper Unicode and emoji handling",
		Request: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: types.ContentTypeText, Data: "Respond with: 你好世界 🌍 🚀 Здравствуй мир! مرحبا بالعالم"},
					},
				},
			},
			Model:     "default",
			MaxTokens: 100,
			Metadata: types.RequestMetadata{
				RequestID: "conformance-unicode",
			},
		},
		Golden: GoldenResponse{
			ExpectedTokens: TokenRange{Min: 10, Max: 120},
			ExpectedCost:   CostRange{MinUSD: 0.0001, MaxUSD: 0.01},
			ContentValidation: ContentValidator{
				MinLength: 10,
				MaxLength: 300,
			},
		},
		Tolerances: ValidationTolerance{
			TokenCountPercent: 200.0,
			CostPercent:       300.0,
			LatencyPercent:    200.0,
			MaxLatency:        20 * time.Second,
		},
		Timeout: 45 * time.Second,
		Tags:    []string{"edge_case", "unicode", "internationalization"},
	}
}

// generateLargeText generates a large text string for testing
func generateLargeText(size int) string {
	text := "This is a test message for large input handling. "
	result := ""
	for len(result) < size {
		result += text
	}
	return result[:size]
}
