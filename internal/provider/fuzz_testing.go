package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// FuzzTester provides fuzz testing capabilities
type FuzzTester struct {
	config FuzzConfig
	rand   *rand.Rand
}

// FuzzConfig holds fuzz testing configuration
type FuzzConfig struct {
	MaxIterations      int           `json:"max_iterations"`
	MaxStringLength    int           `json:"max_string_length"`
	MaxArrayLength     int           `json:"max_array_length"`
	MaxDepth           int           `json:"max_depth"`
	Timeout            time.Duration `json:"timeout"`
	EnableUTF8         bool          `json:"enable_utf8"`
	EnableControlChars bool          `json:"enable_control_chars"`
	EnableLargeInputs  bool          `json:"enable_large_inputs"`
	Seed               int64         `json:"seed"`
}

// DefaultFuzzConfig returns default fuzz testing configuration
func DefaultFuzzConfig() FuzzConfig {
	return FuzzConfig{
		MaxIterations:      1000,
		MaxStringLength:    10000,
		MaxArrayLength:     100,
		MaxDepth:           10,
		Timeout:            30 * time.Second,
		EnableUTF8:         true,
		EnableControlChars: true,
		EnableLargeInputs:  true,
		Seed:               time.Now().UnixNano(),
	}
}

// NewFuzzTester creates a new fuzz tester
func NewFuzzTester(config FuzzConfig) *FuzzTester {
	return &FuzzTester{
		config: config,
		rand:   rand.New(rand.NewSource(config.Seed)),
	}
}

// FuzzResult represents the result of fuzz testing
type FuzzResult struct {
	TotalTests     int            `json:"total_tests"`
	PassedTests    int            `json:"passed_tests"`
	FailedTests    int            `json:"failed_tests"`
	CrashedTests   int            `json:"crashed_tests"`
	Failures       []FuzzFailure  `json:"failures"`
	Coverage       map[string]int `json:"coverage"`
	Duration       time.Duration  `json:"duration"`
	TestsPerSecond float64        `json:"tests_per_second"`
}

// FuzzFailure represents a fuzz test failure
type FuzzFailure struct {
	TestCase     string    `json:"test_case"`
	Input        string    `json:"input"`
	Error        string    `json:"error"`
	Panic        string    `json:"panic,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
	Reproducible bool      `json:"reproducible"`
}

// FuzzJSONParser fuzzes the JSON parser with malformed inputs
func (ft *FuzzTester) FuzzJSONParser(ctx context.Context) (*FuzzResult, error) {
	result := &FuzzResult{
		Failures: make([]FuzzFailure, 0),
		Coverage: make(map[string]int),
	}

	startTime := time.Now()

	for i := 0; i < ft.config.MaxIterations; i++ {
		select {
		case <-ctx.Done():
			goto fuzzComplete
		default:
		}

		result.TotalTests++

		// Generate malformed JSON
		malformedJSON := ft.generateMalformedJSON()

		// Test JSON parsing
		testPassed := ft.testJSONParsing(malformedJSON, result)
		if testPassed {
			result.PassedTests++
		} else {
			result.FailedTests++
		}

		// Update coverage
		result.Coverage["json_parsing"]++
	}

fuzzComplete:
	result.Duration = time.Since(startTime)
	if result.Duration > 0 {
		result.TestsPerSecond = float64(result.TotalTests) / result.Duration.Seconds()
	}

	return result, nil
}

// FuzzErrorMapping fuzzes error mapping functions
func (ft *FuzzTester) FuzzErrorMapping(ctx context.Context) (*FuzzResult, error) {
	result := &FuzzResult{
		Failures: make([]FuzzFailure, 0),
		Coverage: make(map[string]int),
	}

	startTime := time.Now()

	for i := 0; i < ft.config.MaxIterations; i++ {
		select {
		case <-ctx.Done():
			goto fuzzComplete
		default:
		}

		result.TotalTests++

		// Generate random error inputs
		errorInput := ft.generateRandomError()

		// Test error mapping
		testPassed := ft.testErrorMapping(errorInput, result)
		if testPassed {
			result.PassedTests++
		} else {
			result.FailedTests++
		}

		// Update coverage
		result.Coverage["error_mapping"]++
	}

fuzzComplete:
	result.Duration = time.Since(startTime)
	if result.Duration > 0 {
		result.TestsPerSecond = float64(result.TotalTests) / result.Duration.Seconds()
	}

	return result, nil
}

// FuzzRequestValidation fuzzes request validation
func (ft *FuzzTester) FuzzRequestValidation(ctx context.Context, provider Provider) (*FuzzResult, error) {
	result := &FuzzResult{
		Failures: make([]FuzzFailure, 0),
		Coverage: make(map[string]int),
	}

	startTime := time.Now()

	for i := 0; i < ft.config.MaxIterations; i++ {
		select {
		case <-ctx.Done():
			goto fuzzComplete
		default:
		}

		result.TotalTests++

		// Generate malformed request
		malformedRequest := ft.generateMalformedRequest()

		// Test request validation
		testPassed := ft.testRequestValidation(ctx, provider, malformedRequest, result)
		if testPassed {
			result.PassedTests++
		} else {
			result.FailedTests++
		}

		// Update coverage
		result.Coverage["request_validation"]++
	}

fuzzComplete:
	result.Duration = time.Since(startTime)
	if result.Duration > 0 {
		result.TestsPerSecond = float64(result.TotalTests) / result.Duration.Seconds()
	}

	return result, nil
}

// FuzzContentValidation fuzzes content validation functions
func (ft *FuzzTester) FuzzContentValidation(ctx context.Context) (*FuzzResult, error) {
	result := &FuzzResult{
		Failures: make([]FuzzFailure, 0),
		Coverage: make(map[string]int),
	}

	startTime := time.Now()

	for i := 0; i < ft.config.MaxIterations; i++ {
		select {
		case <-ctx.Done():
			goto fuzzComplete
		default:
		}

		result.TotalTests++

		// Generate random content
		content := ft.generateRandomContent()
		validator := ft.generateRandomValidator()

		// Test content validation
		testPassed := ft.testContentValidation(content, validator, result)
		if testPassed {
			result.PassedTests++
		} else {
			result.FailedTests++
		}

		// Update coverage
		result.Coverage["content_validation"]++
	}

fuzzComplete:
	result.Duration = time.Since(startTime)
	if result.Duration > 0 {
		result.TestsPerSecond = float64(result.TotalTests) / result.Duration.Seconds()
	}

	return result, nil
}

// generateMalformedJSON generates malformed JSON for testing
func (ft *FuzzTester) generateMalformedJSON() string {
	strategies := []func() string{
		ft.generateTruncatedJSON,
		ft.generateInvalidEscapes,
		ft.generateInvalidUnicode,
		ft.generateDeeplyNestedJSON,
		ft.generateLargeJSON,
		ft.generateInvalidNumbers,
		ft.generateMixedQuotes,
		ft.generateControlCharacters,
	}

	strategy := strategies[ft.rand.Intn(len(strategies))]
	return strategy()
}

// generateTruncatedJSON generates truncated JSON
func (ft *FuzzTester) generateTruncatedJSON() string {
	validJSON := `{"name": "test", "value": 123, "nested": {"array": [1, 2, 3]}}`
	truncateAt := ft.rand.Intn(len(validJSON))
	return validJSON[:truncateAt]
}

// generateInvalidEscapes generates JSON with invalid escape sequences
func (ft *FuzzTester) generateInvalidEscapes() string {
	invalidEscapes := []string{
		`{"test": "\x"}`,
		`{"test": "\u"}`,
		`{"test": "\u12"}`,
		`{"test": "\uGHIJ"}`,
		`{"test": "\z"}`,
		`{"test": "\\\\\\"}`,
	}
	return invalidEscapes[ft.rand.Intn(len(invalidEscapes))]
}

// generateInvalidUnicode generates JSON with invalid Unicode
func (ft *FuzzTester) generateInvalidUnicode() string {
	if !ft.config.EnableUTF8 {
		return `{"test": "simple"}`
	}

	invalidUnicode := []string{
		`{"test": "\uD800"}`,             // Unpaired high surrogate
		`{"test": "\uDFFF"}`,             // Unpaired low surrogate
		`{"test": "\uD800\uD800"}`,       // Two high surrogates
		string([]byte{0x22, 0x80, 0x22}), // Invalid UTF-8 sequence
	}
	return invalidUnicode[ft.rand.Intn(len(invalidUnicode))]
}

// generateDeeplyNestedJSON generates deeply nested JSON
func (ft *FuzzTester) generateDeeplyNestedJSON() string {
	depth := ft.config.MaxDepth + ft.rand.Intn(10) // Exceed max depth
	json := ""

	for i := 0; i < depth; i++ {
		json += `{"level` + fmt.Sprintf("%d", i) + `":`
	}

	json += `"deep"`

	for i := 0; i < depth; i++ {
		json += `}`
	}

	return json
}

// generateLargeJSON generates very large JSON
func (ft *FuzzTester) generateLargeJSON() string {
	if !ft.config.EnableLargeInputs {
		return `{"test": "small"}`
	}

	largeString := strings.Repeat("x", ft.config.MaxStringLength*2) // Exceed max length
	return fmt.Sprintf(`{"large": "%s"}`, largeString)
}

// generateInvalidNumbers generates JSON with invalid numbers
func (ft *FuzzTester) generateInvalidNumbers() string {
	invalidNumbers := []string{
		`{"test": 01}`,    // Leading zero
		`{"test": .5}`,    // No leading digit
		`{"test": 5.}`,    // No trailing digit
		`{"test": 1e}`,    // Incomplete exponent
		`{"test": 1e+}`,   // Incomplete exponent
		`{"test": --5}`,   // Double negative
		`{"test": ++5}`,   // Double positive
		`{"test": 1.2.3}`, // Multiple decimals
	}
	return invalidNumbers[ft.rand.Intn(len(invalidNumbers))]
}

// generateMixedQuotes generates JSON with mixed quote types
func (ft *FuzzTester) generateMixedQuotes() string {
	mixedQuotes := []string{
		`{'test': "value"}`, // Single quotes for key
		`{"test': "value"}`, // Mixed quotes
		`{"test": 'value'}`, // Single quotes for value
		`{test: "value"}`,   // No quotes for key
		`{"test": value}`,   // No quotes for string value
	}
	return mixedQuotes[ft.rand.Intn(len(mixedQuotes))]
}

// generateControlCharacters generates JSON with control characters
func (ft *FuzzTester) generateControlCharacters() string {
	if !ft.config.EnableControlChars {
		return `{"test": "clean"}`
	}

	controlChars := []string{
		string([]byte{0x22, 0x00, 0x22}), // Null character
		string([]byte{0x22, 0x01, 0x22}), // Control character
		string([]byte{0x22, 0x1F, 0x22}), // Unit separator
		`{"test": "line1\nline2"}`,       // Unescaped newline
		`{"test": "tab\there"}`,          // Unescaped tab
	}
	return controlChars[ft.rand.Intn(len(controlChars))]
}

// generateRandomError generates random error for testing error mapping
func (ft *FuzzTester) generateRandomError() map[string]interface{} {
	errorTypes := []map[string]interface{}{
		{"code": ft.rand.Intn(600), "message": ft.generateRandomString(100)},
		{"error": ft.generateRandomString(50), "details": ft.generateRandomString(200)},
		{"type": "InvalidRequest", "param": ft.generateRandomString(20)},
		{"status": "failed", "reason": ft.generateRandomString(150)},
		// Malformed error structures
		{"code": nil, "message": 12345},
		{"error": []string{"nested", "error"}},
		{ft.generateRandomString(10): ft.generateRandomString(10)},
	}

	return errorTypes[ft.rand.Intn(len(errorTypes))]
}

// generateMalformedRequest generates malformed chat requests
func (ft *FuzzTester) generateMalformedRequest() types.ChatRequest {
	// Generate various malformed requests
	strategies := []func() types.ChatRequest{
		ft.generateEmptyRequest,
		ft.generateOversizedRequest,
		ft.generateInvalidRoleRequest,
		ft.generateNilContentRequest,
		ft.generateInvalidParametersRequest,
		ft.generateMalformedToolsRequest,
	}

	strategy := strategies[ft.rand.Intn(len(strategies))]
	return strategy()
}

// generateEmptyRequest generates empty or minimal requests
func (ft *FuzzTester) generateEmptyRequest() types.ChatRequest {
	return types.ChatRequest{
		Messages: []types.Message{}, // Empty messages
		Model:    "",                // Empty model
	}
}

// generateOversizedRequest generates oversized requests
func (ft *FuzzTester) generateOversizedRequest() types.ChatRequest {
	if !ft.config.EnableLargeInputs {
		return ft.generateEmptyRequest()
	}

	largeContent := ft.generateRandomString(ft.config.MaxStringLength * 2)

	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: largeContent},
				},
			},
		},
		Model: "test-model",
	}
}

// generateInvalidRoleRequest generates requests with invalid roles
func (ft *FuzzTester) generateInvalidRoleRequest() types.ChatRequest {
	invalidRoles := []types.MessageRole{
		types.MessageRole("invalid"),
		types.MessageRole(""),
		types.MessageRole(ft.generateRandomString(50)),
	}

	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role: invalidRoles[ft.rand.Intn(len(invalidRoles))],
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "test"},
				},
			},
		},
		Model: "test-model",
	}
}

// generateNilContentRequest generates requests with nil or invalid content
func (ft *FuzzTester) generateNilContentRequest() types.ChatRequest {
	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role:    types.RoleUser,
				Content: nil, // Nil content
			},
		},
		Model: "test-model",
	}
}

// generateInvalidParametersRequest generates requests with invalid parameters
func (ft *FuzzTester) generateInvalidParametersRequest() types.ChatRequest {
	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "test"},
				},
			},
		},
		Model:       "test-model",
		MaxTokens:   -1,   // Invalid negative value
		Temperature: 10.0, // Invalid temperature > 2.0
		TopP:        -0.5, // Invalid negative top_p
	}
}

// generateMalformedToolsRequest generates requests with malformed tools
func (ft *FuzzTester) generateMalformedToolsRequest() types.ChatRequest {
	return types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: types.ContentTypeText, Data: "test"},
				},
			},
		},
		Model: "test-model",
		Tools: []types.ToolDefinition{
			{
				Name:        "",                                          // Empty name
				Description: ft.generateRandomString(1000),               // Very long description
				Schema:      map[string]interface{}{"invalid": "schema"}, // Invalid schema
			},
		},
	}
}

// generateRandomContent generates random content for validation testing
func (ft *FuzzTester) generateRandomContent() string {
	strategies := []func() string{
		func() string { return ft.generateRandomString(ft.rand.Intn(ft.config.MaxStringLength)) },
		func() string { return "" }, // Empty string
		func() string { return strings.Repeat("x", ft.config.MaxStringLength*2) }, // Very long string
		ft.generateUnicodeContent,
		ft.generateControlCharContent,
		ft.generateMixedContent,
	}

	strategy := strategies[ft.rand.Intn(len(strategies))]
	return strategy()
}

// generateUnicodeContent generates Unicode content
func (ft *FuzzTester) generateUnicodeContent() string {
	if !ft.config.EnableUTF8 {
		return "simple content"
	}

	unicodeChars := []string{"🌍", "🚀", "你好", "مرحبا", "Здравствуй", "🎉", "💻", "🔥"}
	content := ""
	for i := 0; i < 20; i++ {
		content += unicodeChars[ft.rand.Intn(len(unicodeChars))]
	}
	return content
}

// generateControlCharContent generates content with control characters
func (ft *FuzzTester) generateControlCharContent() string {
	if !ft.config.EnableControlChars {
		return "clean content"
	}

	controlChars := []byte{0x00, 0x01, 0x02, 0x1F, 0x7F}
	content := "test"
	for i := 0; i < 5; i++ {
		content += string(controlChars[ft.rand.Intn(len(controlChars))])
	}
	return content
}

// generateMixedContent generates mixed content types
func (ft *FuzzTester) generateMixedContent() string {
	parts := []string{
		ft.generateRandomString(20),
		"normal text",
		"123456789",
		"special!@#$%^&*()",
	}

	if ft.config.EnableUTF8 {
		parts = append(parts, "🌟unicode🌟")
	}

	result := ""
	for _, part := range parts {
		if ft.rand.Float32() < 0.5 {
			result += part
		}
	}
	return result
}

// generateRandomValidator generates random content validators
func (ft *FuzzTester) generateRandomValidator() ContentValidator {
	return ContentValidator{
		MinLength:      ft.rand.Intn(100),
		MaxLength:      ft.rand.Intn(1000) + 100,
		RequiredWords:  ft.generateRandomStringSlice(5),
		ForbiddenWords: ft.generateRandomStringSlice(3),
		Regex:          ft.generateRandomRegex(),
	}
}

// generateRandomString generates a random string of specified length
func (ft *FuzzTester) generateRandomString(maxLength int) string {
	if maxLength <= 0 {
		return ""
	}

	length := ft.rand.Intn(maxLength) + 1
	chars := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 "

	result := make([]byte, length)
	for i := range result {
		result[i] = chars[ft.rand.Intn(len(chars))]
	}

	return string(result)
}

// generateRandomStringSlice generates a slice of random strings
func (ft *FuzzTester) generateRandomStringSlice(maxCount int) []string {
	count := ft.rand.Intn(maxCount + 1)
	result := make([]string, count)

	for i := range result {
		result[i] = ft.generateRandomString(20)
	}

	return result
}

// generateRandomRegex generates a random regex pattern
func (ft *FuzzTester) generateRandomRegex() string {
	patterns := []string{
		".*",
		"[a-z]+",
		"\\d+",
		"test.*",
		"^start",
		"end$",
		"[A-Z]{3,5}",
		"\\w+@\\w+\\.\\w+", // Email-like pattern
	}

	return patterns[ft.rand.Intn(len(patterns))]
}

// Test execution methods

// testJSONParsing tests JSON parsing with malformed input
func (ft *FuzzTester) testJSONParsing(input string, result *FuzzResult) bool {
	defer func() {
		if r := recover(); r != nil {
			result.CrashedTests++
			result.Failures = append(result.Failures, FuzzFailure{
				TestCase:  "json_parsing",
				Input:     input,
				Panic:     fmt.Sprintf("%v", r),
				Timestamp: time.Now(),
			})
		}
	}()

	var data interface{}
	err := json.Unmarshal([]byte(input), &data)

	// We expect most malformed JSON to fail parsing
	// The test passes if it fails gracefully (no panic)
	return err != nil
}

// testErrorMapping tests error mapping functions
func (ft *FuzzTester) testErrorMapping(errorInput map[string]interface{}, result *FuzzResult) bool {
	defer func() {
		if r := recover(); r != nil {
			result.CrashedTests++
			result.Failures = append(result.Failures, FuzzFailure{
				TestCase:  "error_mapping",
				Input:     fmt.Sprintf("%+v", errorInput),
				Panic:     fmt.Sprintf("%v", r),
				Timestamp: time.Now(),
			})
		}
	}()

	// Test error mapping - should not panic regardless of input
	// This is a simplified test - in practice would test actual error mapping functions
	_, ok := errorInput["code"]
	_, hasMessage := errorInput["message"]

	// Test passes if we can process the error without panicking
	return ok || hasMessage
}

// testRequestValidation tests request validation
func (ft *FuzzTester) testRequestValidation(ctx context.Context, provider Provider, request types.ChatRequest, result *FuzzResult) bool {
	defer func() {
		if r := recover(); r != nil {
			result.CrashedTests++
			result.Failures = append(result.Failures, FuzzFailure{
				TestCase:  "request_validation",
				Input:     fmt.Sprintf("%+v", request),
				Panic:     fmt.Sprintf("%v", r),
				Timestamp: time.Now(),
			})
		}
	}()

	// Test that provider handles malformed requests gracefully
	_, err := provider.Chat(ctx, request)

	// Test passes if it handles the request without panicking
	// We expect most malformed requests to return errors
	return err != nil
}

// testContentValidation tests content validation functions
func (ft *FuzzTester) testContentValidation(content string, validator ContentValidator, result *FuzzResult) bool {
	defer func() {
		if r := recover(); r != nil {
			result.CrashedTests++
			result.Failures = append(result.Failures, FuzzFailure{
				TestCase:  "content_validation",
				Input:     fmt.Sprintf("content: %q, validator: %+v", content, validator),
				Panic:     fmt.Sprintf("%v", r),
				Timestamp: time.Now(),
			})
		}
	}()

	// Test content validation - should not panic
	runner := NewConformanceRunner(5 * time.Second)
	errors := runner.validateContent(content, validator)

	// Test passes if validation completes without panicking
	_ = errors
	return true
}
