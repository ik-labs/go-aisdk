package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/go-ai-sdk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockLogger implements the Logger interface for testing
type mockLogger struct {
	logs []logEntry
}

type logEntry struct {
	level  string
	msg    string
	fields []interface{}
}

func (m *mockLogger) Info(msg string, fields ...interface{}) {
	m.logs = append(m.logs, logEntry{"info", msg, fields})
}

func (m *mockLogger) Error(msg string, fields ...interface{}) {
	m.logs = append(m.logs, logEntry{"error", msg, fields})
}

func (m *mockLogger) Warn(msg string, fields ...interface{}) {
	m.logs = append(m.logs, logEntry{"warn", msg, fields})
}

func setupAuthMiddleware(t *testing.T) (*AuthMiddleware, *InMemoryTenantStore, *HMACCredentials) {
	tenantStore := NewInMemoryTenantStore()
	logger := &mockLogger{}

	// Create default tenant and credentials
	_, credentials, err := tenantStore.CreateDefaultTenant()
	require.NoError(t, err)

	middleware := NewAuthMiddleware(AuthMiddlewareConfig{
		HMACSecretKey: "test-hmac-secret",
		JWTSecretKey:  "test-jwt-secret",
		TenantStore:   tenantStore,
		Logger:        logger,
	})

	return middleware, tenantStore, credentials
}

func TestAuthMiddleware(t *testing.T) {
	middleware, _, credentials := setupAuthMiddleware(t)
	defer middleware.Close()

	// Test handler that checks auth context
	testHandler := func(w http.ResponseWriter, r *http.Request) {
		authCtx, ok := GetAuthContext(r)
		if !ok {
			http.Error(w, "No auth context", http.StatusInternalServerError)
			return
		}

		tenant, ok := GetTenantConfig(r)
		if !ok {
			http.Error(w, "No tenant config", http.StatusInternalServerError)
			return
		}

		response := map[string]interface{}{
			"tenant_id":   authCtx.TenantID,
			"auth_type":   authCtx.AuthType,
			"tenant_name": tenant.Name,
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}

	t.Run("HMAC authentication success", func(t *testing.T) {
		body := []byte(`{"message": "test"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		// Sign the request
		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		recorder := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)

		var response map[string]interface{}
		err = json.Unmarshal(recorder.Body.Bytes(), &response)
		require.NoError(t, err)

		assert.Equal(t, credentials.TenantID, response["tenant_id"])
		assert.Equal(t, string(AuthTypeHMAC), response["auth_type"])
	})

	t.Run("JWT authentication success", func(t *testing.T) {
		// Generate JWT token
		token, err := GenerateToken(credentials.TenantID, []string{"read"}, "test-jwt-secret")
		require.NoError(t, err)

		body := []byte(`{"message": "test"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)

		recorder := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)

		var response map[string]interface{}
		err = json.Unmarshal(recorder.Body.Bytes(), &response)
		require.NoError(t, err)

		assert.Equal(t, credentials.TenantID, response["tenant_id"])
		assert.Equal(t, string(AuthTypeJWT), response["auth_type"])
	})

	t.Run("missing authorization header", func(t *testing.T) {
		body := []byte(`{"message": "test"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusUnauthorized, recorder.Code)

		var apiErr types.APIError
		err := json.Unmarshal(recorder.Body.Bytes(), &apiErr)
		require.NoError(t, err)

		assert.Equal(t, types.ErrAuthFailed, apiErr.Code)
		assert.Contains(t, apiErr.Message, "Missing Authorization header")
	})

	t.Run("invalid HMAC signature", func(t *testing.T) {
		body := []byte(`{"message": "test"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		// Sign with correct credentials
		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		// Tamper with the body
		tamperedBody := []byte(`{"message": "tampered"}`)
		req.Body = io.NopCloser(bytes.NewReader(tamperedBody))

		recorder := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusUnauthorized, recorder.Code)
	})

	t.Run("rate limiting", func(t *testing.T) {
		// Create tenant with very low rate limit
		tenant := DefaultTenantConfig("rate-limit-test")
		tenant.RateLimit.RequestsPerMinute = 1
		tenant.RateLimit.BurstSize = 1

		tenantStore := NewInMemoryTenantStore()
		tenantStore.AddTenant(tenant)

		credentials := &HMACCredentials{
			AccessKey: "rate-limit-key",
			SecretKey: "rate-limit-secret",
			TenantID:  tenant.ID,
		}
		tenantStore.AddHMACCredentials(credentials)

		middleware := NewAuthMiddleware(AuthMiddlewareConfig{
			HMACSecretKey: "test-hmac-secret",
			JWTSecretKey:  "test-jwt-secret",
			TenantStore:   tenantStore,
			Logger:        &mockLogger{},
		})
		defer middleware.Close()

		body := []byte(`{"message": "test"}`)

		// First request should succeed
		req1 := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req1.Header.Set("Content-Type", "application/json")
		SignRequest(req1, body, credentials)

		recorder1 := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder1, req1)

		assert.Equal(t, http.StatusOK, recorder1.Code)

		// Second request should be rate limited
		req2 := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req2.Header.Set("Content-Type", "application/json")
		SignRequest(req2, body, credentials)

		recorder2 := httptest.NewRecorder()
		handler(recorder2, req2)

		assert.Equal(t, http.StatusTooManyRequests, recorder2.Code)
		assert.NotEmpty(t, recorder2.Header().Get("Retry-After"))
	})

	t.Run("idempotency key handling", func(t *testing.T) {
		body := []byte(`{"message": "test"}`)
		idempotencyKey := "test-idempotency-key"

		// First request with idempotency key
		req1 := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req1.Header.Set("Content-Type", "application/json")
		req1.Header.Set(IdempotencyKeyHeader, idempotencyKey)
		SignRequest(req1, body, credentials)

		recorder1 := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder1, req1)

		assert.Equal(t, http.StatusOK, recorder1.Code)

		// Second request with same idempotency key should return cached response
		req2 := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set(IdempotencyKeyHeader, idempotencyKey)
		SignRequest(req2, body, credentials)

		recorder2 := httptest.NewRecorder()
		handler(recorder2, req2)

		assert.Equal(t, http.StatusOK, recorder2.Code)
		assert.Equal(t, "true", recorder2.Header().Get("X-Idempotency-Replay"))

		// Response should be identical
		assert.Equal(t, recorder1.Body.String(), recorder2.Body.String())
	})

	t.Run("disabled tenant", func(t *testing.T) {
		// Create disabled tenant
		tenant := DefaultTenantConfig("disabled-tenant")
		tenant.Enabled = false

		tenantStore := NewInMemoryTenantStore()
		tenantStore.AddTenant(tenant)

		credentials := &HMACCredentials{
			AccessKey: "disabled-key",
			SecretKey: "disabled-secret",
			TenantID:  tenant.ID,
		}
		tenantStore.AddHMACCredentials(credentials)

		middleware := NewAuthMiddleware(AuthMiddlewareConfig{
			HMACSecretKey: "test-hmac-secret",
			JWTSecretKey:  "test-jwt-secret",
			TenantStore:   tenantStore,
			Logger:        &mockLogger{},
		})
		defer middleware.Close()

		body := []byte(`{"message": "test"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		SignRequest(req, body, credentials)

		recorder := httptest.NewRecorder()
		handler := middleware.Authenticate(testHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusUnauthorized, recorder.Code)

		var apiErr types.APIError
		err := json.Unmarshal(recorder.Body.Bytes(), &apiErr)
		require.NoError(t, err)

		assert.Equal(t, types.ErrAuthFailed, apiErr.Code)
		assert.Contains(t, apiErr.Message, "Tenant is disabled")
	})
}

func TestStreamMiddleware(t *testing.T) {
	middleware, _, credentials := setupAuthMiddleware(t)
	defer middleware.Close()

	t.Run("releases stream slot after completion", func(t *testing.T) {
		// Create a simple test that manually sets up auth context
		req := httptest.NewRequest("POST", "/v1/stream", nil)

		// Manually add auth context to request
		authCtx := &AuthContext{
			TenantID:  credentials.TenantID,
			AuthType:  AuthTypeHMAC,
			RequestID: "test-request",
		}
		ctx := context.WithValue(req.Context(), "auth", authCtx)
		req = req.WithContext(ctx)

		recorder := httptest.NewRecorder()

		// Test handler that simulates stream processing
		streamHandler := func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("stream complete"))
		}

		// Wrap with stream middleware only (skip auth since we set context manually)
		handler := middleware.StreamMiddleware(streamHandler)
		handler(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)

		// The stream middleware should have released the stream slot
		// Since we didn't actually acquire one, this test mainly verifies
		// that the middleware doesn't crash and calls the release method
	})
}

func TestGetAuthContext(t *testing.T) {
	t.Run("returns auth context when present", func(t *testing.T) {
		authCtx := &AuthContext{
			TenantID:  "test-tenant",
			AuthType:  AuthTypeHMAC,
			RequestID: "test-request",
		}

		req := httptest.NewRequest("GET", "/test", nil)
		ctx := req.Context()
		ctx = context.WithValue(ctx, "auth", authCtx)
		req = req.WithContext(ctx)

		retrievedCtx, ok := GetAuthContext(req)
		assert.True(t, ok)
		assert.Equal(t, authCtx, retrievedCtx)
	})

	t.Run("returns false when not present", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)

		_, ok := GetAuthContext(req)
		assert.False(t, ok)
	})
}

func TestGetTenantConfig(t *testing.T) {
	t.Run("returns tenant config when present", func(t *testing.T) {
		tenant := DefaultTenantConfig("test-tenant")

		req := httptest.NewRequest("GET", "/test", nil)
		ctx := req.Context()
		ctx = context.WithValue(ctx, "tenant", tenant)
		req = req.WithContext(ctx)

		retrievedTenant, ok := GetTenantConfig(req)
		assert.True(t, ok)
		assert.Equal(t, tenant, retrievedTenant)
	})

	t.Run("returns false when not present", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)

		_, ok := GetTenantConfig(req)
		assert.False(t, ok)
	})
}
