package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

const (
	// JWT constants
	JWTAuthorizationHeader = "Authorization"
	JWTBearerScheme        = "Bearer"
	JWTExpirationTime      = 10 * time.Minute // 10 minutes as per requirements

	// JWT header
	JWTAlgorithm = "HS256"
	JWTType      = "JWT"
)

// JWTVerifier handles JWT token verification
type JWTVerifier struct {
	secretKey    []byte
	timeProvider func() time.Time // For testing
}

// NewJWTVerifier creates a new JWT verifier
func NewJWTVerifier(secretKey string) *JWTVerifier {
	return &JWTVerifier{
		secretKey:    []byte(secretKey),
		timeProvider: time.Now,
	}
}

// JWTHeader represents the JWT header
type JWTHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
}

// VerifyRequest verifies a JWT token from HTTP request
func (j *JWTVerifier) VerifyRequest(r *http.Request) (*AuthContext, error) {
	// Extract token from Authorization header
	token, err := j.extractToken(r)
	if err != nil {
		return nil, types.NewAPIError(types.ErrAuthFailed, fmt.Sprintf("Invalid JWT token format: %v", err))
	}

	// Verify and parse token
	claims, err := j.verifyToken(token)
	if err != nil {
		return nil, types.NewAPIError(types.ErrAuthFailed, fmt.Sprintf("JWT verification failed: %v", err))
	}

	// Create auth context
	authCtx := &AuthContext{
		TenantID:  claims.TenantID,
		AuthType:  AuthTypeJWT,
		RequestID: r.Header.Get("X-Request-ID"),
		Timestamp: j.timeProvider(),
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
		Scopes:    claims.Scopes,
	}

	return authCtx, nil
}

// extractToken extracts JWT token from Authorization header
func (j *JWTVerifier) extractToken(r *http.Request) (string, error) {
	authHeader := r.Header.Get(JWTAuthorizationHeader)
	if authHeader == "" {
		return "", fmt.Errorf("missing Authorization header")
	}

	if !strings.HasPrefix(authHeader, JWTBearerScheme+" ") {
		return "", fmt.Errorf("invalid authorization scheme, expected %s", JWTBearerScheme)
	}

	token := strings.TrimPrefix(authHeader, JWTBearerScheme+" ")
	if token == "" {
		return "", fmt.Errorf("empty JWT token")
	}

	return token, nil
}

// verifyToken verifies and parses a JWT token
func (j *JWTVerifier) verifyToken(token string) (*JWTClaims, error) {
	// Split token into parts
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid JWT format, expected 3 parts")
	}

	headerB64, payloadB64, signatureB64 := parts[0], parts[1], parts[2]

	// Decode and verify header
	header, err := j.decodeHeader(headerB64)
	if err != nil {
		return nil, fmt.Errorf("invalid JWT header: %v", err)
	}

	if header.Algorithm != JWTAlgorithm {
		return nil, fmt.Errorf("unsupported algorithm: %s", header.Algorithm)
	}

	// Verify signature
	expectedSig := j.computeSignature(headerB64 + "." + payloadB64)
	actualSig, err := base64.RawURLEncoding.DecodeString(signatureB64)
	if err != nil {
		return nil, fmt.Errorf("invalid signature encoding: %v", err)
	}

	if !hmac.Equal(expectedSig, actualSig) {
		return nil, fmt.Errorf("signature verification failed")
	}

	// Decode and verify claims
	claims, err := j.decodeClaims(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("invalid JWT claims: %v", err)
	}

	// Verify expiration
	now := j.timeProvider()
	if now.After(claims.ExpiresAt) {
		return nil, fmt.Errorf("token expired at %v", claims.ExpiresAt)
	}

	// Verify issued at time (not in the future)
	if now.Before(claims.IssuedAt.Add(-time.Minute)) { // Allow 1 minute clock skew
		return nil, fmt.Errorf("token issued in the future: %v", claims.IssuedAt)
	}

	return claims, nil
}

// decodeHeader decodes and validates JWT header
func (j *JWTVerifier) decodeHeader(headerB64 string) (*JWTHeader, error) {
	headerBytes, err := base64.RawURLEncoding.DecodeString(headerB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode header: %v", err)
	}

	var header JWTHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, fmt.Errorf("failed to parse header JSON: %v", err)
	}

	return &header, nil
}

// decodeClaims decodes and validates JWT claims
func (j *JWTVerifier) decodeClaims(payloadB64 string) (*JWTClaims, error) {
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode payload: %v", err)
	}

	var claims JWTClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, fmt.Errorf("failed to parse claims JSON: %v", err)
	}

	return &claims, nil
}

// computeSignature computes HMAC-SHA256 signature for JWT
func (j *JWTVerifier) computeSignature(data string) []byte {
	mac := hmac.New(sha256.New, j.secretKey)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// GenerateToken generates a new JWT token for a tenant
func GenerateToken(tenantID string, scopes []string, secretKey string) (string, error) {
	now := time.Now()

	// Create header
	header := JWTHeader{
		Algorithm: JWTAlgorithm,
		Type:      JWTType,
	}

	headerBytes, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("failed to marshal header: %v", err)
	}

	// Create claims
	claims := JWTClaims{
		TenantID:  tenantID,
		Scopes:    scopes,
		IssuedAt:  now,
		ExpiresAt: now.Add(JWTExpirationTime),
	}

	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("failed to marshal claims: %v", err)
	}

	// Encode header and claims
	headerB64 := base64.RawURLEncoding.EncodeToString(headerBytes)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claimsBytes)

	// Create signature
	data := headerB64 + "." + claimsB64
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(data))
	signature := mac.Sum(nil)
	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)

	// Combine parts
	token := headerB64 + "." + claimsB64 + "." + signatureB64

	return token, nil
}
