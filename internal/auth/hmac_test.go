package auth

import (
	"bytes"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHMACVerifier(t *testing.T) {
	secretKey := "test-secret-key"
	verifier := NewHMACVerifier(secretKey)

	credentials := &HMACCredentials{
		AccessKey: "test-access-key",
		SecretKey: secretKey,
		TenantID:  "test-tenant",
	}

	t.Run("valid signature", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		// Sign the request
		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		// Verify the signature
		authCtx, err := verifier.VerifyRequest(req, body, credentials)
		require.NoError(t, err)

		assert.Equal(t, credentials.TenantID, authCtx.TenantID)
		assert.Equal(t, AuthTypeHMAC, authCtx.AuthType)
	})

	t.Run("invalid signature", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		// Sign with correct credentials
		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		// Verify with different secret
		wrongCredentials := &HMACCredentials{
			AccessKey: credentials.AccessKey,
			SecretKey: "wrong-secret",
			TenantID:  credentials.TenantID,
		}

		_, err = verifier.VerifyRequest(req, body, wrongCredentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Signature verification failed")
	})

	t.Run("missing authorization header", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		_, err := verifier.VerifyRequest(req, body, credentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing Authorization header")
	})

	t.Run("invalid authorization scheme", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer invalid-token")

		_, err := verifier.VerifyRequest(req, body, credentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid authorization scheme")
	})

	t.Run("missing timestamp header", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))
		req.Header.Set("Authorization", "HMAC-SHA256 AccessKey=test-key, Signature=test-sig")

		_, err := verifier.VerifyRequest(req, body, credentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing X-Timestamp header")
	})

	t.Run("timestamp outside clock skew", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		// Set timestamp 5 minutes in the past (outside 2-minute tolerance)
		oldTimestamp := time.Now().Add(-5 * time.Minute).Unix()
		req.Header.Set("Authorization", "HMAC-SHA256 AccessKey=test-key, Signature=test-sig")
		req.Header.Set("X-Timestamp", strconv.FormatInt(oldTimestamp, 10))

		_, err := verifier.VerifyRequest(req, body, credentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside acceptable clock skew")
	})

	t.Run("wrong access key", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		// Sign with correct credentials
		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		// Verify with different access key
		wrongCredentials := &HMACCredentials{
			AccessKey: "wrong-access-key",
			SecretKey: credentials.SecretKey,
			TenantID:  credentials.TenantID,
		}

		_, err = verifier.VerifyRequest(req, body, wrongCredentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Invalid access key")
	})

	t.Run("body tampering detection", func(t *testing.T) {
		originalBody := []byte(`{"message": "hello world"}`)
		tamperedBody := []byte(`{"message": "hello world modified"}`)

		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(originalBody))

		// Sign with original body
		err := SignRequest(req, originalBody, credentials)
		require.NoError(t, err)

		// Verify with tampered body
		_, err = verifier.VerifyRequest(req, tamperedBody, credentials)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Signature verification failed")
	})
}

func TestSignRequest(t *testing.T) {
	credentials := &HMACCredentials{
		AccessKey: "test-access-key",
		SecretKey: "test-secret-key",
		TenantID:  "test-tenant",
	}

	t.Run("signs request correctly", func(t *testing.T) {
		body := []byte(`{"message": "hello world"}`)
		req := httptest.NewRequest("POST", "/v1/chat", bytes.NewReader(body))

		err := SignRequest(req, body, credentials)
		require.NoError(t, err)

		// Check headers are set
		authHeader := req.Header.Get("Authorization")
		assert.Contains(t, authHeader, "HMAC-SHA256")
		assert.Contains(t, authHeader, "AccessKey="+credentials.AccessKey)
		assert.Contains(t, authHeader, "Signature=")

		timestampHeader := req.Header.Get("X-Timestamp")
		assert.NotEmpty(t, timestampHeader)

		// Verify timestamp is recent
		timestamp, err := strconv.ParseInt(timestampHeader, 10, 64)
		require.NoError(t, err)

		timeDiff := time.Now().Unix() - timestamp
		assert.True(t, timeDiff >= 0 && timeDiff <= 5, "Timestamp should be recent")
	})
}

func TestParseAuthParams(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected map[string]string
	}{
		{
			name:  "single parameter",
			input: "AccessKey=test-key",
			expected: map[string]string{
				"AccessKey": "test-key",
			},
		},
		{
			name:  "multiple parameters",
			input: "AccessKey=test-key, Signature=test-sig",
			expected: map[string]string{
				"AccessKey": "test-key",
				"Signature": "test-sig",
			},
		},
		{
			name:  "parameters with spaces",
			input: " AccessKey = test-key , Signature = test-sig ",
			expected: map[string]string{
				"AccessKey": "test-key",
				"Signature": "test-sig",
			},
		},
		{
			name:     "empty input",
			input:    "",
			expected: map[string]string{},
		},
		{
			name:     "invalid format",
			input:    "invalid-format",
			expected: map[string]string{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := parseAuthParams(test.input)
			assert.Equal(t, test.expected, result)
		})
	}
}

func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		remoteAddr string
		expected   string
	}{
		{
			name: "X-Forwarded-For single IP",
			headers: map[string]string{
				"X-Forwarded-For": "192.168.1.1",
			},
			remoteAddr: "10.0.0.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name: "X-Forwarded-For multiple IPs",
			headers: map[string]string{
				"X-Forwarded-For": "192.168.1.1, 10.0.0.1, 172.16.0.1",
			},
			remoteAddr: "10.0.0.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name: "X-Real-IP",
			headers: map[string]string{
				"X-Real-IP": "192.168.1.1",
			},
			remoteAddr: "10.0.0.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "RemoteAddr fallback",
			headers:    map[string]string{},
			remoteAddr: "192.168.1.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "RemoteAddr without port",
			headers:    map[string]string{},
			remoteAddr: "192.168.1.1",
			expected:   "192.168.1.1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = test.remoteAddr

			for key, value := range test.headers {
				req.Header.Set(key, value)
			}

			result := getClientIP(req)
			assert.Equal(t, test.expected, result)
		})
	}
}
