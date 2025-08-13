package gateway

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/logging"
	"github.com/example/go-ai-sdk/internal/types"
)

func TestMiddlewareIntegration(t *testing.T) {
	// Create a buffer to capture logs
	var logBuf bytes.Buffer
	handler := slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})
	slogger := slog.New(handler)

	// Create server with middleware
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for this test
	server := NewServer(config, slogger)

	t.Run("request correlation and logging", func(t *testing.T) {
		// Create a valid chat request
		reqBody := types.ChatRequest{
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
			Model: "test-model",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-ID", "test-req-123")
		req.Header.Set("User-Agent", "test-client/1.0")

		w := httptest.NewRecorder()

		// Execute request
		server.httpServer.Handler.ServeHTTP(w, req)

		// Parse log entries
		logOutput := logBuf.String()
		logLines := strings.Split(strings.TrimSpace(logOutput), "\n")

		// Should have multiple log entries
		if len(logLines) < 3 {
			t.Errorf("Expected at least 3 log entries, got %d", len(logLines))
		}

		// Check for request start log
		var requestStartLog map[string]interface{}
		if err := json.Unmarshal([]byte(logLines[0]), &requestStartLog); err != nil {
			t.Fatalf("Failed to parse request start log: %v", err)
		}

		if requestStartLog["msg"] != "HTTP request started" {
			t.Errorf("Expected 'HTTP request started', got %v", requestStartLog["msg"])
		}

		if requestStartLog["request_id"] != "test-req-123" {
			t.Errorf("Expected request_id 'test-req-123', got %v", requestStartLog["request_id"])
		}

		if requestStartLog["method"] != "POST" {
			t.Errorf("Expected method 'POST', got %v", requestStartLog["method"])
		}

		if requestStartLog["user_agent"] != "test-client/1.0" {
			t.Errorf("Expected user_agent 'test-client/1.0', got %v", requestStartLog["user_agent"])
		}

		// Check for processing request log
		var processingLog map[string]interface{}
		found := false
		for _, line := range logLines {
			var entry map[string]interface{}
			if err := json.Unmarshal([]byte(line), &entry); err == nil {
				if entry["msg"] == "Processing request" {
					processingLog = entry
					found = true
					break
				}
			}
		}

		if !found {
			t.Error("Expected 'Processing request' log entry")
		} else {
			if processingLog["request_id"] != "test-req-123" {
				t.Errorf("Expected request_id 'test-req-123' in processing log, got %v", processingLog["request_id"])
			}

			if processingLog["model"] != "test-model" {
				t.Errorf("Expected model 'test-model', got %v", processingLog["model"])
			}

			// Should have prompt hash but not content (default config)
			if _, exists := processingLog["prompt_hash"]; !exists {
				t.Error("Expected prompt_hash in processing log")
			}

			if _, exists := processingLog["prompt_content"]; exists {
				t.Error("Expected prompt_content to be absent with default config")
			}
		}

		// Check response headers
		if w.Header().Get("X-Request-ID") != "test-req-123" {
			t.Errorf("Expected X-Request-ID header 'test-req-123', got %s", w.Header().Get("X-Request-ID"))
		}

		// Check security headers
		expectedHeaders := map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"X-XSS-Protection":       "1; mode=block",
		}

		for header, expected := range expectedHeaders {
			if got := w.Header().Get(header); got != expected {
				t.Errorf("Expected %s header to be %s, got %s", header, expected, got)
			}
		}
	})

	t.Run("error handling and logging", func(t *testing.T) {
		logBuf.Reset()

		// Create invalid request (malformed JSON)
		req := httptest.NewRequest("POST", "/v1/chat", strings.NewReader("{invalid json"))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()

		// Execute request
		server.httpServer.Handler.ServeHTTP(w, req)

		// Should return 400 Bad Request
		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}

		// Check that error was logged
		logOutput := logBuf.String()
		if !strings.Contains(logOutput, "HTTP request started") {
			t.Error("Expected request start to be logged")
		}

		if !strings.Contains(logOutput, "HTTP request completed") {
			t.Error("Expected request completion to be logged")
		}

		// Parse the completion log to check status code
		logLines := strings.Split(strings.TrimSpace(logOutput), "\n")
		var completionLog map[string]interface{}
		for _, line := range logLines {
			var entry map[string]interface{}
			if err := json.Unmarshal([]byte(line), &entry); err == nil {
				if entry["msg"] == "HTTP request completed" {
					completionLog = entry
					break
				}
			}
		}

		if completionLog["status_code"] != float64(400) {
			t.Errorf("Expected status_code 400 in completion log, got %v", completionLog["status_code"])
		}
	})

	t.Run("timeout handling", func(t *testing.T) {
		logBuf.Reset()

		// For this test, we'll just verify that the timeout middleware is in place
		// by checking that requests complete within a reasonable time
		// A full timeout test would require a slow handler, which is complex to set up

		reqBody := types.ChatRequest{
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
			Model: "test-model",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()

		// Execute request
		start := time.Now()
		server.httpServer.Handler.ServeHTTP(w, req)
		duration := time.Since(start)

		// Request should complete quickly (not timeout)
		if duration > 5*time.Second {
			t.Errorf("Request took too long: %v", duration)
		}

		// Should get a routing error (403) since no providers are configured
		if w.Code != http.StatusForbidden {
			t.Errorf("Expected status 403 (routing error), got %d", w.Code)
		}
	})
}

func TestPIIRedactionInLogs(t *testing.T) {
	// Create a buffer to capture logs
	var logBuf bytes.Buffer
	handler := slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})
	slogger := slog.New(handler)

	// Create server with prompt logging enabled
	config := DefaultConfig()
	config.Auth.Enabled = false
	server := NewServer(config, slogger)

	// Override the logger to enable prompt logging for this test
	loggingConfig := &logging.Config{
		Level:      slog.LevelInfo,
		RedactPII:  true,
		LogPrompts: true, // Enable prompt logging
	}
	server.logger = logging.NewLogger(loggingConfig, handler)

	// Create request with PII in the message
	reqBody := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{
						Type: types.ContentTypeText,
						Data: "My email is user@example.com and my API key is sk-1234567890abcdef",
					},
				},
			},
		},
		Model: "test-model",
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	// Execute request
	server.httpServer.Handler.ServeHTTP(w, req)

	// Check logs for PII redaction
	logOutput := logBuf.String()

	// Should not contain the original email or API key
	if strings.Contains(logOutput, "user@example.com") {
		t.Error("Expected email to be redacted from logs")
	}

	if strings.Contains(logOutput, "sk-1234567890abcdef") {
		t.Error("Expected API key to be redacted from logs")
	}

	// Should contain redacted markers
	if !strings.Contains(logOutput, "[REDACTED]") {
		t.Error("Expected [REDACTED] markers in logs")
	}
}
