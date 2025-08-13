package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/example/go-ai-sdk/internal/types"
)

// AuthMiddleware handles authentication and authorization
type AuthMiddleware struct {
	hmacVerifier       *HMACVerifier
	jwtVerifier        *JWTVerifier
	rateLimiter        *RateLimiter
	idempotencyManager *IdempotencyManager
	tenantStore        TenantStore
	logger             Logger
}

// TenantStore interface for tenant configuration storage
type TenantStore interface {
	GetTenant(tenantID string) (*TenantConfig, error)
	GetTenantByAccessKey(accessKey string) (*TenantConfig, *HMACCredentials, error)
}

// Logger interface for structured logging
type Logger interface {
	Info(msg string, fields ...interface{})
	Error(msg string, fields ...interface{})
	Warn(msg string, fields ...interface{})
}

// AuthMiddlewareConfig holds configuration for the auth middleware
type AuthMiddlewareConfig struct {
	HMACSecretKey string
	JWTSecretKey  string
	TenantStore   TenantStore
	Logger        Logger
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware(config AuthMiddlewareConfig) *AuthMiddleware {
	return &AuthMiddleware{
		hmacVerifier:       NewHMACVerifier(config.HMACSecretKey),
		jwtVerifier:        NewJWTVerifier(config.JWTSecretKey),
		rateLimiter:        NewRateLimiter(),
		idempotencyManager: NewIdempotencyManager(),
		tenantStore:        config.TenantStore,
		logger:             config.Logger,
	}
}

// Close cleans up middleware resources
func (am *AuthMiddleware) Close() {
	am.idempotencyManager.Close()
}

// Authenticate is the main authentication middleware
func (am *AuthMiddleware) Authenticate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Read request body for HMAC verification and idempotency
		body, err := io.ReadAll(r.Body)
		if err != nil {
			am.writeError(w, types.NewAPIError(types.ErrInvalidParams, "Failed to read request body"))
			return
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))

		// Determine authentication type and verify
		authCtx, tenant, err := am.authenticateRequest(r, body)
		if err != nil {
			am.logger.Error("Authentication failed", "error", err, "ip", getClientIP(r))
			am.writeError(w, err)
			return
		}

		// Check if tenant is enabled
		if !tenant.Enabled {
			am.writeError(w, types.NewAPIError(types.ErrAuthFailed, "Tenant is disabled"))
			return
		}

		// Rate limiting
		if err := am.checkRateLimit(authCtx.TenantID, tenant.RateLimit, r.Method == "POST" && strings.Contains(r.URL.Path, "/stream")); err != nil {
			am.logger.Warn("Rate limit exceeded", "tenant_id", authCtx.TenantID, "ip", authCtx.IPAddress)
			am.writeRateLimitError(w, err)
			return
		}

		// Add auth context to request
		ctx := context.WithValue(r.Context(), "auth", authCtx)
		ctx = context.WithValue(ctx, "tenant", tenant)
		r = r.WithContext(ctx)

		// Log successful authentication
		am.logger.Info("Request authenticated",
			"tenant_id", authCtx.TenantID,
			"auth_type", authCtx.AuthType,
			"request_id", authCtx.RequestID,
			"ip", authCtx.IPAddress)

		// Handle idempotency for non-streaming requests
		if r.Method == "POST" && !strings.Contains(r.URL.Path, "/stream") {
			idempotencyKey := r.Header.Get(IdempotencyKeyHeader)
			if idempotencyKey != "" {
				// Validate idempotency key format
				if err := ValidateIdempotencyKey(idempotencyKey); err != nil {
					am.writeError(w, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("Invalid idempotency key: %v", err)))
					return
				}

				// Check for existing response
				if existing, found := am.idempotencyManager.Get(authCtx.TenantID, idempotencyKey, body); found {
					// Return cached response
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("X-Idempotency-Replay", "true")
					w.WriteHeader(http.StatusOK)
					w.Write(existing.Response)

					am.logger.Info("Idempotency key replay",
						"tenant_id", authCtx.TenantID,
						"key", idempotencyKey,
						"created_at", existing.CreatedAt)
					return
				}

				// Wrap response writer to capture response for idempotency
				wrapper := &responseWrapper{
					ResponseWriter: w,
					body:           &bytes.Buffer{},
					statusCode:     http.StatusOK,
				}

				// Call next handler with wrapper
				next(wrapper, r)

				// Store response for idempotency
				if wrapper.statusCode == http.StatusOK {
					am.idempotencyManager.Store(authCtx.TenantID, idempotencyKey, body, wrapper.body.Bytes())
				}
				return
			}
		}

		// Call next handler normally
		next(w, r)
	}
}

// authenticateRequest determines auth type and verifies credentials
func (am *AuthMiddleware) authenticateRequest(r *http.Request, body []byte) (*AuthContext, *TenantConfig, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return nil, nil, types.NewAPIError(types.ErrAuthFailed, "Missing Authorization header")
	}

	// Determine authentication type
	if strings.HasPrefix(authHeader, "HMAC-SHA256 ") {
		return am.authenticateHMAC(r, body)
	} else if strings.HasPrefix(authHeader, "Bearer ") {
		return am.authenticateJWT(r)
	} else {
		return nil, nil, types.NewAPIError(types.ErrAuthFailed, "Unsupported authentication scheme")
	}
}

// authenticateHMAC handles HMAC authentication
func (am *AuthMiddleware) authenticateHMAC(r *http.Request, body []byte) (*AuthContext, *TenantConfig, error) {
	// Extract access key from Authorization header
	authHeader := r.Header.Get("Authorization")
	params := parseAuthParams(strings.TrimPrefix(authHeader, "HMAC-SHA256 "))
	accessKey, ok := params["AccessKey"]
	if !ok {
		return nil, nil, types.NewAPIError(types.ErrAuthFailed, "Missing AccessKey in Authorization header")
	}

	// Get tenant and credentials by access key
	tenant, credentials, err := am.tenantStore.GetTenantByAccessKey(accessKey)
	if err != nil {
		return nil, nil, types.NewAPIError(types.ErrAuthFailed, "Invalid access key")
	}

	// Verify HMAC signature
	authCtx, err := am.hmacVerifier.VerifyRequest(r, body, credentials)
	if err != nil {
		return nil, nil, err
	}

	return authCtx, tenant, nil
}

// authenticateJWT handles JWT authentication
func (am *AuthMiddleware) authenticateJWT(r *http.Request) (*AuthContext, *TenantConfig, error) {
	// Verify JWT token
	authCtx, err := am.jwtVerifier.VerifyRequest(r)
	if err != nil {
		return nil, nil, err
	}

	// Get tenant configuration
	tenant, err := am.tenantStore.GetTenant(authCtx.TenantID)
	if err != nil {
		return nil, nil, types.NewAPIError(types.ErrAuthFailed, "Invalid tenant")
	}

	return authCtx, tenant, nil
}

// checkRateLimit checks rate limits for the tenant
func (am *AuthMiddleware) checkRateLimit(tenantID string, config RateLimitConfig, isStream bool) error {
	// Check request rate limit
	if err := am.rateLimiter.CheckRequest(tenantID, config); err != nil {
		return err
	}

	// Check concurrent stream limit for streaming requests
	if isStream {
		if err := am.rateLimiter.CheckStream(tenantID, config); err != nil {
			return err
		}
	}

	return nil
}

// writeError writes an API error response
func (am *AuthMiddleware) writeError(w http.ResponseWriter, err error) {
	var apiErr *types.APIError
	var ok bool

	if apiErr, ok = err.(*types.APIError); !ok {
		apiErr = types.NewAPIError(types.ErrAuthFailed, err.Error())
	}

	statusCode := am.errorCodeToHTTPStatus(apiErr.Code)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(apiErr)
}

// writeRateLimitError writes a rate limit error with Retry-After header
func (am *AuthMiddleware) writeRateLimitError(w http.ResponseWriter, err error) {
	apiErr, ok := err.(*types.APIError)
	if !ok {
		am.writeError(w, err)
		return
	}

	// Extract retry_after_ms from error data
	if apiErr.Data.RetryAfterMS > 0 {
		retryAfterSeconds := apiErr.Data.RetryAfterMS / 1000
		if retryAfterSeconds < 1 {
			retryAfterSeconds = 1
		}
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfterSeconds))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	json.NewEncoder(w).Encode(apiErr)
}

// errorCodeToHTTPStatus maps API error codes to HTTP status codes
func (am *AuthMiddleware) errorCodeToHTTPStatus(code types.ErrorCode) int {
	switch code {
	case types.ErrInvalidParams:
		return http.StatusBadRequest
	case types.ErrAuthFailed:
		return http.StatusUnauthorized
	case types.ErrPolicyViolation:
		return http.StatusForbidden
	case types.ErrTimeout:
		return http.StatusRequestTimeout
	case types.ErrRequestTooLarge:
		return http.StatusRequestEntityTooLarge
	case types.ErrRateLimited:
		return http.StatusTooManyRequests
	case types.ErrProviderUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// GetAuthContext extracts auth context from request context
func GetAuthContext(r *http.Request) (*AuthContext, bool) {
	authCtx, ok := r.Context().Value("auth").(*AuthContext)
	return authCtx, ok
}

// GetTenantConfig extracts tenant config from request context
func GetTenantConfig(r *http.Request) (*TenantConfig, bool) {
	tenant, ok := r.Context().Value("tenant").(*TenantConfig)
	return tenant, ok
}

// StreamMiddleware handles stream-specific middleware (releases stream slots)
func (am *AuthMiddleware) StreamMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authCtx, ok := GetAuthContext(r)
		if !ok {
			am.writeError(w, types.NewAPIError(types.ErrAuthFailed, "Missing authentication context"))
			return
		}

		// Ensure stream slot is released when request completes
		defer am.rateLimiter.ReleaseStream(authCtx.TenantID)

		next(w, r)
	}
}

// responseWrapper captures response data for idempotency
type responseWrapper struct {
	http.ResponseWriter
	body       *bytes.Buffer
	statusCode int
}

func (rw *responseWrapper) Write(data []byte) (int, error) {
	// Write to both the original response and our buffer
	rw.body.Write(data)
	return rw.ResponseWriter.Write(data)
}

func (rw *responseWrapper) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}
