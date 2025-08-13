package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

const (
	// HMAC headers
	HMACAuthorizationHeader = "Authorization"
	HMACTimestampHeader     = "X-Timestamp"
	HMACSignatureHeader     = "X-Signature"

	// Clock skew tolerance (±2 minutes as per requirements)
	ClockSkewTolerance = 2 * time.Minute

	// HMAC signature format
	HMACAuthScheme = "HMAC-SHA256"
)

// HMACVerifier handles HMAC signature verification
type HMACVerifier struct {
	secretKey    []byte
	clockSkew    time.Duration
	timeProvider func() time.Time // For testing
}

// NewHMACVerifier creates a new HMAC verifier
func NewHMACVerifier(secretKey string) *HMACVerifier {
	return &HMACVerifier{
		secretKey:    []byte(secretKey),
		clockSkew:    ClockSkewTolerance,
		timeProvider: time.Now,
	}
}

// HMACSignature represents an HMAC signature with metadata
type HMACSignature struct {
	AccessKey string
	Signature string
	Timestamp int64
	Method    string
	Path      string
	Body      []byte
}

// VerifyRequest verifies an HMAC-signed HTTP request
func (h *HMACVerifier) VerifyRequest(r *http.Request, body []byte, credentials *HMACCredentials) (*AuthContext, error) {
	// Extract signature components from headers
	sig, err := h.extractSignature(r)
	if err != nil {
		return nil, types.NewAPIError(types.ErrAuthFailed, fmt.Sprintf("Invalid HMAC signature format: %v", err))
	}

	// Verify timestamp is within clock skew tolerance
	if err := h.verifyTimestamp(sig.Timestamp); err != nil {
		return nil, types.NewAPIError(types.ErrAuthFailed, fmt.Sprintf("Timestamp verification failed: %v", err))
	}

	// Verify access key matches credentials
	if sig.AccessKey != credentials.AccessKey {
		return nil, types.NewAPIError(types.ErrAuthFailed, "Invalid access key")
	}

	// Compute expected signature
	expectedSig := h.computeSignature(sig.Method, sig.Path, sig.Timestamp, body, credentials.SecretKey)

	// Compare signatures using constant-time comparison
	if !hmac.Equal([]byte(sig.Signature), []byte(expectedSig)) {
		return nil, types.NewAPIError(types.ErrAuthFailed, "Signature verification failed")
	}

	// Create auth context
	authCtx := &AuthContext{
		TenantID:  credentials.TenantID,
		AuthType:  AuthTypeHMAC,
		RequestID: r.Header.Get("X-Request-ID"),
		Timestamp: time.Unix(sig.Timestamp, 0),
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}

	return authCtx, nil
}

// extractSignature extracts HMAC signature components from HTTP headers
func (h *HMACVerifier) extractSignature(r *http.Request) (*HMACSignature, error) {
	// Parse Authorization header: "HMAC-SHA256 AccessKey=<key>, Signature=<sig>"
	authHeader := r.Header.Get(HMACAuthorizationHeader)
	if authHeader == "" {
		return nil, fmt.Errorf("missing Authorization header")
	}

	if !strings.HasPrefix(authHeader, HMACAuthScheme+" ") {
		return nil, fmt.Errorf("invalid authorization scheme, expected %s", HMACAuthScheme)
	}

	// Parse key-value pairs from auth header
	authParams := strings.TrimPrefix(authHeader, HMACAuthScheme+" ")
	params := parseAuthParams(authParams)

	accessKey, ok := params["AccessKey"]
	if !ok {
		return nil, fmt.Errorf("missing AccessKey in Authorization header")
	}

	signature, ok := params["Signature"]
	if !ok {
		return nil, fmt.Errorf("missing Signature in Authorization header")
	}

	// Parse timestamp header
	timestampStr := r.Header.Get(HMACTimestampHeader)
	if timestampStr == "" {
		return nil, fmt.Errorf("missing %s header", HMACTimestampHeader)
	}

	timestamp, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid timestamp format: %v", err)
	}

	return &HMACSignature{
		AccessKey: accessKey,
		Signature: signature,
		Timestamp: timestamp,
		Method:    r.Method,
		Path:      r.URL.Path,
	}, nil
}

// verifyTimestamp checks if the timestamp is within acceptable clock skew
func (h *HMACVerifier) verifyTimestamp(timestamp int64) error {
	now := h.timeProvider()
	requestTime := time.Unix(timestamp, 0)

	timeDiff := now.Sub(requestTime)
	if timeDiff < 0 {
		timeDiff = -timeDiff
	}

	if timeDiff > h.clockSkew {
		return fmt.Errorf("timestamp %d is outside acceptable clock skew of %v", timestamp, h.clockSkew)
	}

	return nil
}

// computeSignature computes the HMAC-SHA256 signature for a request
func (h *HMACVerifier) computeSignature(method, path string, timestamp int64, body []byte, secretKey string) string {
	// Create canonical string: METHOD\nPATH\nTIMESTAMP\nBODY_HASH
	bodyHash := sha256.Sum256(body)
	canonicalString := fmt.Sprintf("%s\n%s\n%d\n%x",
		method, path, timestamp, bodyHash)

	// Compute HMAC-SHA256
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(canonicalString))
	signature := mac.Sum(nil)

	return hex.EncodeToString(signature)
}

// SignRequest signs an HTTP request with HMAC-SHA256
func SignRequest(r *http.Request, body []byte, credentials *HMACCredentials) error {
	timestamp := time.Now().Unix()

	// Compute signature
	verifier := &HMACVerifier{} // Just for the compute method
	signature := verifier.computeSignature(r.Method, r.URL.Path, timestamp, body, credentials.SecretKey)

	// Set headers
	r.Header.Set(HMACAuthorizationHeader, fmt.Sprintf("%s AccessKey=%s, Signature=%s",
		HMACAuthScheme, credentials.AccessKey, signature))
	r.Header.Set(HMACTimestampHeader, strconv.FormatInt(timestamp, 10))

	return nil
}

// parseAuthParams parses key-value pairs from Authorization header
func parseAuthParams(params string) map[string]string {
	result := make(map[string]string)

	// Split by comma and parse key=value pairs
	pairs := strings.Split(params, ",")
	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if idx := strings.Index(pair, "="); idx > 0 {
			key := strings.TrimSpace(pair[:idx])
			value := strings.TrimSpace(pair[idx+1:])
			result[key] = value
		}
	}

	return result
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxies)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP in the chain
		if idx := strings.Index(xff, ","); idx > 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}

	// Fall back to RemoteAddr
	if idx := strings.LastIndex(r.RemoteAddr, ":"); idx > 0 {
		return r.RemoteAddr[:idx]
	}

	return r.RemoteAddr
}
