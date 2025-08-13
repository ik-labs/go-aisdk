package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)

	require.NotNil(t, server)
	assert.Equal(t, config.Port, server.config.Port)
	assert.NotNil(t, server.httpServer)
	assert.NotNil(t, server.router)
	assert.NotNil(t, server.streamManager)
}

func TestHealthEndpoints(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)
	mux := server.setupRoutes()

	t.Run("liveness endpoint", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/live", nil)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))

		var response map[string]interface{}
		err := json.Unmarshal(recorder.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "alive", response["status"])
		assert.NotNil(t, response["timestamp"])
	})

	t.Run("readiness endpoint - ready", func(t *testing.T) {
		server.configLoaded = true

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))

		var response map[string]interface{}
		err := json.Unmarshal(recorder.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "ready", response["status"])
	})

	t.Run("readiness endpoint - not ready", func(t *testing.T) {
		server.configLoaded = false

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)

		var response map[string]interface{}
		err := json.Unmarshal(recorder.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "not_ready", response["status"])
		assert.Equal(t, "configuration not loaded", response["reason"])
	})
}

func TestChatEndpoint(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)
	mux := server.setupRoutes()

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/chat", nil)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	})

	t.Run("invalid JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader([]byte("invalid json")))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusBadRequest, recorder.Code)

		var apiErr types.APIError
		err := json.Unmarshal(recorder.Body.Bytes(), &apiErr)
		require.NoError(t, err)
		assert.Equal(t, types.ErrInvalidParams, apiErr.Code)
	})

	t.Run("valid request structure", func(t *testing.T) {
		chatReq := types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: "text", Data: "Hello"},
					},
				},
			},
			Model: "test-model",
		}

		reqBody, err := json.Marshal(chatReq)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		// This will fail routing since we don't have providers configured,
		// but it should parse the request successfully
		// The exact error depends on router implementation
		assert.True(t, recorder.Code >= 400)
	})
}

func TestStreamEndpoint(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)
	mux := server.setupRoutes()

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/stream", nil)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	})

	t.Run("invalid JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/stream", bytes.NewReader([]byte("invalid json")))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusBadRequest, recorder.Code)
	})
}

func TestCORSMiddleware(t *testing.T) {
	t.Run("CORS disabled", func(t *testing.T) {
		config := DefaultConfig()
		config.CORS.Enabled = false
		config.Auth.Enabled = false // Disable auth for testing
		server := NewServer(config, nil)

		handler := server.corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Origin", "https://example.com")
		recorder := httptest.NewRecorder()

		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("CORS enabled with allowlist", func(t *testing.T) {
		config := DefaultConfig()
		config.CORS.Enabled = true
		config.CORS.AllowOrigins = []string{"https://example.com", "https://test.com"}
		config.CORS.AllowHeaders = []string{"Content-Type", "Authorization"}
		config.CORS.AllowMethods = []string{"GET", "POST"}
		config.Auth.Enabled = false // Disable auth for testing
		server := NewServer(config, nil)

		handler := server.corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Origin", "https://example.com")
		recorder := httptest.NewRecorder()

		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "https://example.com", recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "Content-Type, Authorization", recorder.Header().Get("Access-Control-Allow-Headers"))
		assert.Equal(t, "GET, POST", recorder.Header().Get("Access-Control-Allow-Methods"))
	})

	t.Run("preflight request", func(t *testing.T) {
		config := DefaultConfig()
		config.CORS.Enabled = true
		config.CORS.AllowOrigins = []string{"*"}
		config.Auth.Enabled = false // Disable auth for testing
		server := NewServer(config, nil)

		handler := server.corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
			t.Error("Handler should not be called for OPTIONS request")
		})

		req := httptest.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", "https://example.com")
		recorder := httptest.NewRecorder()

		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
	})
}

func TestErrorCodeToHTTPStatus(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)

	tests := []struct {
		code     types.ErrorCode
		expected int
	}{
		{types.ErrInvalidParams, http.StatusBadRequest},
		{types.ErrAuthFailed, http.StatusUnauthorized},
		{types.ErrPolicyViolation, http.StatusForbidden},
		{types.ErrTimeout, http.StatusRequestTimeout},
		{types.ErrRequestTooLarge, http.StatusRequestEntityTooLarge},
		{types.ErrRateLimited, http.StatusTooManyRequests},
		{types.ErrProviderUnavailable, http.StatusServiceUnavailable},
		{"unknown_error", http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(string(test.code), func(t *testing.T) {
			status := server.errorCodeToHTTPStatus(test.code)
			assert.Equal(t, test.expected, status)
		})
	}
}

func TestGracefulShutdown(t *testing.T) {
	config := DefaultConfig()
	config.Port = "0"           // Use random available port
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- server.Start(ctx)
	}()

	// Give server time to start
	time.Sleep(100 * time.Millisecond)

	// Cancel context to trigger shutdown
	cancel()

	// Wait for shutdown
	select {
	case err := <-errChan:
		// Shutdown should complete without error
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Server shutdown timed out")
	}
}

func TestRequestSizeLimit(t *testing.T) {
	config := DefaultConfig()
	config.MaxRequestSize = 100 // Very small limit for testing
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)
	mux := server.setupRoutes()

	// Create a request larger than the limit
	largeData := make([]byte, 200)
	for i := range largeData {
		largeData[i] = 'a'
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(largeData))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestGenerateRequestID(t *testing.T) {
	config := DefaultConfig()
	config.Auth.Enabled = false // Disable auth for testing
	server := NewServer(config, nil)

	id1 := server.generateRequestID()
	time.Sleep(1 * time.Nanosecond) // Ensure different timestamps
	id2 := server.generateRequestID()

	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2)
	assert.Contains(t, id1, "req_")
	assert.Contains(t, id2, "req_")
}
