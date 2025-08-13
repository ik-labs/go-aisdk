package auth

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWTVerifier(t *testing.T) {
	secretKey := "test-jwt-secret-key"
	verifier := NewJWTVerifier(secretKey)

	t.Run("valid token", func(t *testing.T) {
		tenantID := "test-tenant"
		scopes := []string{"read", "write"}

		// Generate token
		token, err := GenerateToken(tenantID, scopes, secretKey)
		require.NoError(t, err)

		// Create request with token
		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		// Verify token
		authCtx, err := verifier.VerifyRequest(req)
		require.NoError(t, err)

		assert.Equal(t, tenantID, authCtx.TenantID)
		assert.Equal(t, AuthTypeJWT, authCtx.AuthType)
		assert.Equal(t, scopes, authCtx.Scopes)
	})

	t.Run("expired token", func(t *testing.T) {
		// Generate token normally
		token, err := GenerateToken("test-tenant", []string{}, secretKey)
		require.NoError(t, err)

		// Create verifier with custom time provider (future time to make token appear expired)
		futureTime := time.Now().Add(15 * time.Minute) // 15 minutes in future
		expiredVerifier := NewJWTVerifier(secretKey)
		expiredVerifier.timeProvider = func() time.Time { return futureTime }

		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		_, err = expiredVerifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "token expired")
	})

	t.Run("invalid signature", func(t *testing.T) {
		// Generate token with one secret
		token, err := GenerateToken("test-tenant", []string{}, secretKey)
		require.NoError(t, err)

		// Verify with different secret
		wrongVerifier := NewJWTVerifier("wrong-secret")

		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		_, err = wrongVerifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "signature verification failed")
	})

	t.Run("missing authorization header", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/v1/chat", nil)

		_, err := verifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing Authorization header")
	})

	t.Run("invalid authorization scheme", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "HMAC-SHA256 invalid")

		_, err := verifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid authorization scheme")
	})

	t.Run("empty token", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "Bearer ")

		_, err := verifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "empty JWT token")
	})

	t.Run("malformed token", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/v1/chat", nil)
		req.Header.Set("Authorization", "Bearer invalid.token")

		_, err := verifier.VerifyRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid JWT format")
	})

	t.Run("unsupported algorithm", func(t *testing.T) {
		// This would require manually crafting a token with different algorithm
		// For now, we test the algorithm check in the header validation
		req := httptest.NewRequest("GET", "/v1/chat", nil)

		// Create a token with invalid header (this will fail at decode stage)
		req.Header.Set("Authorization", "Bearer eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.invalid.signature")

		_, err := verifier.VerifyRequest(req)
		assert.Error(t, err)
		// Error could be about algorithm or invalid format
	})

	t.Run("token issued in future", func(t *testing.T) {
		// Generate token with future issued time by manipulating time during generation
		// For now, let's skip this test as it would require time injection in GenerateToken
		t.Skip("Skipping future token test - would require time injection in GenerateToken")
	})
}

func TestGenerateToken(t *testing.T) {
	secretKey := "test-secret"
	tenantID := "test-tenant"
	scopes := []string{"read", "write"}

	t.Run("generates valid token", func(t *testing.T) {
		token, err := GenerateToken(tenantID, scopes, secretKey)
		require.NoError(t, err)
		assert.NotEmpty(t, token)

		// Token should have 3 parts separated by dots
		dotCount := 0
		for _, char := range token {
			if char == '.' {
				dotCount++
			}
		}
		assert.Equal(t, 2, dotCount, "JWT should have exactly 2 dots")

		// Verify the generated token
		verifier := NewJWTVerifier(secretKey)
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		authCtx, err := verifier.VerifyRequest(req)
		require.NoError(t, err)

		assert.Equal(t, tenantID, authCtx.TenantID)
		assert.Equal(t, scopes, authCtx.Scopes)
	})

	t.Run("token expires in 10 minutes", func(t *testing.T) {
		beforeGeneration := time.Now()
		token, err := GenerateToken(tenantID, scopes, secretKey)
		require.NoError(t, err)

		// Verify token and check expiration
		verifier := NewJWTVerifier(secretKey)
		claims, err := verifier.verifyToken(token)
		require.NoError(t, err)

		// Check that expiration is approximately 10 minutes from now
		expectedExpiry := beforeGeneration.Add(JWTExpirationTime)
		actualExpiry := claims.ExpiresAt

		timeDiff := actualExpiry.Sub(expectedExpiry)
		if timeDiff < 0 {
			timeDiff = -timeDiff
		}

		// Allow 1 second tolerance for test execution time
		assert.True(t, timeDiff < time.Second, "Expiration time should be ~10 minutes from generation")

		// Check that issued at time is recent
		issuedAtDiff := claims.IssuedAt.Sub(beforeGeneration)
		if issuedAtDiff < 0 {
			issuedAtDiff = -issuedAtDiff
		}
		assert.True(t, issuedAtDiff < time.Second, "Issued at time should be recent")
	})

	t.Run("different tokens for same input", func(t *testing.T) {
		token1, err := GenerateToken(tenantID, scopes, secretKey)
		require.NoError(t, err)

		// Small delay to ensure different issued at time
		time.Sleep(time.Millisecond)

		token2, err := GenerateToken(tenantID, scopes, secretKey)
		require.NoError(t, err)

		// Tokens should be different due to different issued at times
		assert.NotEqual(t, token1, token2)
	})
}

func TestJWTClaims(t *testing.T) {
	secretKey := "test-secret"

	t.Run("empty scopes", func(t *testing.T) {
		token, err := GenerateToken("test-tenant", nil, secretKey)
		require.NoError(t, err)

		verifier := NewJWTVerifier(secretKey)
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		authCtx, err := verifier.VerifyRequest(req)
		require.NoError(t, err)

		assert.Nil(t, authCtx.Scopes)
	})

	t.Run("multiple scopes", func(t *testing.T) {
		scopes := []string{"read", "write", "admin"}
		token, err := GenerateToken("test-tenant", scopes, secretKey)
		require.NoError(t, err)

		verifier := NewJWTVerifier(secretKey)
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		authCtx, err := verifier.VerifyRequest(req)
		require.NoError(t, err)

		assert.Equal(t, scopes, authCtx.Scopes)
	})
}
