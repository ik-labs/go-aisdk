package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewLogger(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	config := &Config{
		Level:      slog.LevelInfo,
		RedactPII:  true,
		LogPrompts: false,
	}

	logger := NewLogger(config, handler)

	if logger == nil {
		t.Fatal("Expected logger to be created")
	}

	if logger.redactPII != true {
		t.Error("Expected PII redaction to be enabled")
	}

	if logger.logPrompts != false {
		t.Error("Expected prompt logging to be disabled")
	}
}

func TestPIIRedaction(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	config := &Config{
		RedactPII:  true,
		LogPrompts: true,
	}

	logger := NewLogger(config, handler)

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Bearer token",
			input:    "Authorization: Bearer sk-1234567890abcdef",
			expected: "Authorization: [REDACTED]",
		},
		{
			name:     "Email address",
			input:    "Contact user@example.com for support",
			expected: "Contact [REDACTED] for support",
		},
		{
			name:     "Phone number",
			input:    "Call 555-123-4567 for help",
			expected: "Call [REDACTED] for help",
		},
		{
			name:     "API key",
			input:    "api_key=sk-1234567890abcdef",
			expected: "api_key=[REDACTED]",
		},
		{
			name:     "No PII",
			input:    "This is a normal message",
			expected: "This is a normal message",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := logger.redactText(tt.input)
			if result != tt.expected {
				t.Errorf("Expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestLogRequest(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	config := &Config{
		RedactPII:  true,
		LogPrompts: false,
	}

	logger := NewLogger(config, handler)
	ctx := context.Background()

	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{
						Type: types.ContentTypeText,
						Data: "Hello, world!",
					},
				},
			},
		},
		Model:       "gpt-4",
		MaxTokens:   100,
		Temperature: 0.7,
		Stream:      false,
		Metadata: types.RequestMetadata{
			RequestID: "req_123",
			UserID:    "user_456",
		},
	}

	logger.LogRequest(ctx, req, "tenant_789")

	// Parse the logged JSON
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log entry: %v", err)
	}

	// Verify key fields
	if logEntry["msg"] != "Processing request" {
		t.Errorf("Expected message 'Processing request', got %v", logEntry["msg"])
	}

	if logEntry["request_id"] != "req_123" {
		t.Errorf("Expected request_id 'req_123', got %v", logEntry["request_id"])
	}

	if logEntry["tenant_id"] != "tenant_789" {
		t.Errorf("Expected tenant_id 'tenant_789', got %v", logEntry["tenant_id"])
	}

	if logEntry["model"] != "gpt-4" {
		t.Errorf("Expected model 'gpt-4', got %v", logEntry["model"])
	}

	// Should have prompt hash but not content (since LogPrompts is false)
	if _, exists := logEntry["prompt_hash"]; !exists {
		t.Error("Expected prompt_hash to be present")
	}

	if _, exists := logEntry["prompt_content"]; exists {
		t.Error("Expected prompt_content to be absent when LogPrompts is false")
	}
}

func TestLogRequestWithPrompts(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	config := &Config{
		RedactPII:  true,
		LogPrompts: true, // Enable prompt logging
	}

	logger := NewLogger(config, handler)
	ctx := context.Background()

	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{
						Type: types.ContentTypeText,
						Data: "My email is user@example.com",
					},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "req_123",
		},
	}

	logger.LogRequest(ctx, req, "tenant_789")

	// Parse the logged JSON
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log entry: %v", err)
	}

	// Should have both prompt hash and redacted content
	if _, exists := logEntry["prompt_hash"]; !exists {
		t.Error("Expected prompt_hash to be present")
	}

	promptContent, exists := logEntry["prompt_content"]
	if !exists {
		t.Error("Expected prompt_content to be present when LogPrompts is true")
	}

	// Content should be redacted
	if content, ok := promptContent.(string); ok {
		if strings.Contains(content, "user@example.com") {
			t.Error("Expected email to be redacted in prompt content")
		}
		if !strings.Contains(content, "[REDACTED]") {
			t.Error("Expected [REDACTED] to appear in prompt content")
		}
	}
}

func TestLogError(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	logger := NewLogger(DefaultConfig(), handler)
	ctx := context.Background()

	apiErr := &types.APIError{
		Code:      types.ErrRateLimited,
		Message:   "Rate limit exceeded",
		RequestID: "req_123",
		Temporary: true,
		Data: types.ErrorData{
			RetryAfterMS: 1000,
			Provider:     "openai",
			Model:        "gpt-4",
		},
	}

	logger.LogError(ctx, apiErr, "req_123", "additional", "field")

	// Parse the logged JSON
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log entry: %v", err)
	}

	// Verify error fields
	if logEntry["level"] != "ERROR" {
		t.Errorf("Expected ERROR level, got %v", logEntry["level"])
	}

	if logEntry["error_code"] != string(types.ErrRateLimited) {
		t.Errorf("Expected error_code '%s', got %v", types.ErrRateLimited, logEntry["error_code"])
	}

	if logEntry["temporary"] != true {
		t.Errorf("Expected temporary true, got %v", logEntry["temporary"])
	}

	if logEntry["provider"] != "openai" {
		t.Errorf("Expected provider 'openai', got %v", logEntry["provider"])
	}

	if logEntry["additional"] != "field" {
		t.Errorf("Expected additional field, got %v", logEntry["additional"])
	}
}

func TestLogResponse(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	logger := NewLogger(DefaultConfig(), handler)
	ctx := context.Background()

	resp := &types.ChatResponse{
		ID:    "resp_123",
		Model: "gpt-4",
		Usage: types.Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
		Cost: types.Cost{
			USD:       0.001,
			Estimated: false,
			Version:   "2024-01",
		},
		Metadata: types.ResponseMetadata{
			RequestID:      "req_123",
			RouteID:        "route_456",
			Provider:       "openai",
			Model:          "gpt-4",
			ProcessingTime: 500 * time.Millisecond,
			FirstTokenTime: 100 * time.Millisecond,
			Cached:         false,
		},
	}

	duration := 500 * time.Millisecond
	logger.LogResponse(ctx, resp, duration)

	// Parse the logged JSON
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log entry: %v", err)
	}

	// Verify response fields
	if logEntry["msg"] != "Request completed" {
		t.Errorf("Expected message 'Request completed', got %v", logEntry["msg"])
	}

	if logEntry["request_id"] != "req_123" {
		t.Errorf("Expected request_id 'req_123', got %v", logEntry["request_id"])
	}

	if logEntry["total_tokens"] != float64(30) {
		t.Errorf("Expected total_tokens 30, got %v", logEntry["total_tokens"])
	}

	if logEntry["cost_usd"] != 0.001 {
		t.Errorf("Expected cost_usd 0.001, got %v", logEntry["cost_usd"])
	}

	if logEntry["first_token_time_ms"] != float64(100) {
		t.Errorf("Expected first_token_time_ms 100, got %v", logEntry["first_token_time_ms"])
	}
}

func TestHashContent(t *testing.T) {
	logger := NewLogger(DefaultConfig(), slog.Default().Handler())

	content1 := "Hello, world!"
	content2 := "Hello, world!"
	content3 := "Different content"

	hash1 := logger.hashContent(content1)
	hash2 := logger.hashContent(content2)
	hash3 := logger.hashContent(content3)

	// Same content should produce same hash
	if hash1 != hash2 {
		t.Error("Expected same content to produce same hash")
	}

	// Different content should produce different hash
	if hash1 == hash3 {
		t.Error("Expected different content to produce different hash")
	}

	// Hash should be 16 characters (first 16 chars of SHA256 hex)
	if len(hash1) != 16 {
		t.Errorf("Expected hash length 16, got %d", len(hash1))
	}
}

func TestLogCapabilityDowngrade(t *testing.T) {
	var buf bytes.Buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})

	logger := NewLogger(DefaultConfig(), handler)
	ctx := context.Background()

	logger.LogCapabilityDowngrade(ctx, "req_123", "tools", "model does not support tools")

	// Parse the logged JSON
	var logEntry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log entry: %v", err)
	}

	// Verify warning level and fields
	if logEntry["level"] != "WARN" {
		t.Errorf("Expected WARN level, got %v", logEntry["level"])
	}

	if logEntry["msg"] != "Capability downgrade" {
		t.Errorf("Expected message 'Capability downgrade', got %v", logEntry["msg"])
	}

	if logEntry["capability"] != "tools" {
		t.Errorf("Expected capability 'tools', got %v", logEntry["capability"])
	}
}
