package auth

import (
	"time"
)

// AuthType represents the type of authentication
type AuthType string

const (
	AuthTypeHMAC AuthType = "hmac"
	AuthTypeJWT  AuthType = "jwt"
)

// TenantConfig holds configuration for a specific tenant
type TenantConfig struct {
	ID         string            `json:"id" yaml:"id"`
	Name       string            `json:"name" yaml:"name"`
	APIKeys    map[string]string `json:"api_keys" yaml:"api_keys"` // provider -> key
	RateLimit  RateLimitConfig   `json:"rate_limit" yaml:"rate_limit"`
	DailyQuota QuotaConfig       `json:"daily_quota" yaml:"daily_quota"`
	Enabled    bool              `json:"enabled" yaml:"enabled"`
	CreatedAt  time.Time         `json:"created_at" yaml:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at" yaml:"updated_at"`
}

// RateLimitConfig defines rate limiting parameters for a tenant
type RateLimitConfig struct {
	RequestsPerMinute int `json:"requests_per_minute" yaml:"requests_per_minute"`
	ConcurrentStreams int `json:"concurrent_streams" yaml:"concurrent_streams"`
	BurstSize         int `json:"burst_size" yaml:"burst_size"`
}

// QuotaConfig defines daily usage quotas for a tenant
type QuotaConfig struct {
	MaxRequests int     `json:"max_requests" yaml:"max_requests"`
	MaxTokens   int     `json:"max_tokens" yaml:"max_tokens"`
	MaxCostUSD  float64 `json:"max_cost_usd" yaml:"max_cost_usd"`
	ResetHour   int     `json:"reset_hour" yaml:"reset_hour"` // Hour of day (0-23) when quota resets
}

// AuthContext holds authentication information for a request
type AuthContext struct {
	TenantID  string    `json:"tenant_id"`
	AuthType  AuthType  `json:"auth_type"`
	RequestID string    `json:"request_id"`
	Timestamp time.Time `json:"timestamp"`
	IPAddress string    `json:"ip_address"`
	UserAgent string    `json:"user_agent"`
	Scopes    []string  `json:"scopes,omitempty"`
}

// HMACCredentials holds HMAC signing credentials
type HMACCredentials struct {
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	TenantID  string `json:"tenant_id"`
}

// JWTClaims represents JWT token claims
type JWTClaims struct {
	TenantID  string    `json:"tenant_id"`
	Scopes    []string  `json:"scopes,omitempty"`
	IssuedAt  time.Time `json:"iat"`
	ExpiresAt time.Time `json:"exp"`
	Subject   string    `json:"sub,omitempty"`
}

// IdempotencyKey represents an idempotency key with metadata
type IdempotencyKey struct {
	Key       string    `json:"key"`
	TenantID  string    `json:"tenant_id"`
	Hash      string    `json:"hash"`     // Hash of request body
	Response  []byte    `json:"response"` // Cached response
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// DefaultRateLimitConfig returns default rate limiting configuration
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		RequestsPerMinute: 1000,
		ConcurrentStreams: 200,
		BurstSize:         100,
	}
}

// DefaultQuotaConfig returns default quota configuration
func DefaultQuotaConfig() QuotaConfig {
	return QuotaConfig{
		MaxRequests: 100000,
		MaxTokens:   10000000,
		MaxCostUSD:  1000.0,
		ResetHour:   0, // Reset at midnight UTC
	}
}

// DefaultTenantConfig returns default tenant configuration
func DefaultTenantConfig(tenantID string) *TenantConfig {
	now := time.Now()
	return &TenantConfig{
		ID:         tenantID,
		Name:       tenantID,
		APIKeys:    make(map[string]string),
		RateLimit:  DefaultRateLimitConfig(),
		DailyQuota: DefaultQuotaConfig(),
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}
