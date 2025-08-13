package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// CacheStore defines the interface for cache storage backends
type CacheStore interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	Close() error
}

// CacheableRequest represents a request that can be cached
type CacheableRequest struct {
	Provider        string                 `json:"provider"`
	Model           string                 `json:"model"`
	Messages        []types.Message        `json:"messages"`
	MaxTokens       int                    `json:"max_tokens,omitempty"`
	Temperature     float64                `json:"temperature,omitempty"`
	TopP            float64                `json:"top_p,omitempty"`
	ResponseFormat  map[string]interface{} `json:"response_format,omitempty"`
	JSONMode        bool                   `json:"json_mode,omitempty"`
	ToolSchemasHash string                 `json:"tool_schemas_hash"`
	PolicyVersion   string                 `json:"policy_version"`
	PolicyDigest    string                 `json:"policy_digest"`
	CapabilityFlags map[string]bool        `json:"capability_flags"`
	TenantID        string                 `json:"tenant_id"` // Always required
}

// CachedResponse represents a cached response
type CachedResponse struct {
	Response  *types.ChatResponse `json:"response"`
	CachedAt  time.Time           `json:"cached_at"`
	ExpiresAt time.Time           `json:"expires_at"`
}

// CacheMetrics tracks cache performance
type CacheMetrics struct {
	Hits        int64     `json:"hits"`
	Misses      int64     `json:"misses"`
	Errors      int64     `json:"errors"`
	HitRatio    float64   `json:"hit_ratio"`
	LastUpdated time.Time `json:"last_updated"`
}

// CacheConfig holds cache configuration
type CacheConfig struct {
	DefaultTTL   time.Duration `json:"default_ttl"`
	MaxKeySize   int           `json:"max_key_size"`
	MaxValueSize int           `json:"max_value_size"`
	Enabled      bool          `json:"enabled"`
}

// RequestHasher generates deterministic cache keys
type RequestHasher struct{}

// Hash generates a deterministic hash for a cacheable request
func (h *RequestHasher) Hash(req CacheableRequest) (string, error) {
	// Normalize the request for consistent hashing
	normalized := h.normalizeRequest(req)

	// Convert to JSON for hashing
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request for hashing: %w", err)
	}

	// Generate SHA-256 hash
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

// normalizeRequest ensures consistent field ordering and formatting
func (h *RequestHasher) normalizeRequest(req CacheableRequest) CacheableRequest {
	// Create a copy to avoid modifying the original
	normalized := req

	// Sort capability flags for consistent ordering
	if normalized.CapabilityFlags != nil {
		// Convert to sorted slice of key-value pairs for consistent JSON marshaling
		keys := make([]string, 0, len(normalized.CapabilityFlags))
		for k := range normalized.CapabilityFlags {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		sortedFlags := make(map[string]bool)
		for _, k := range keys {
			sortedFlags[k] = normalized.CapabilityFlags[k]
		}
		normalized.CapabilityFlags = sortedFlags
	}

	// Ensure consistent float precision
	if normalized.Temperature != 0 {
		normalized.Temperature = float64(int(normalized.Temperature*1000)) / 1000
	}
	if normalized.TopP != 0 {
		normalized.TopP = float64(int(normalized.TopP*1000)) / 1000
	}

	return normalized
}

// HashToolSchemas generates a hash for tool schemas
func (h *RequestHasher) HashToolSchemas(tools []types.ToolDefinition) string {
	if len(tools) == 0 {
		return ""
	}

	// Sort tools by name for consistent ordering
	sortedTools := make([]types.ToolDefinition, len(tools))
	copy(sortedTools, tools)
	sort.Slice(sortedTools, func(i, j int) bool {
		return sortedTools[i].Name < sortedTools[j].Name
	})

	// Generate hash
	data, _ := json.Marshal(sortedTools)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// CacheError represents cache-specific errors
type CacheError struct {
	Op  string
	Err error
}

func (e *CacheError) Error() string {
	return fmt.Sprintf("cache %s: %v", e.Op, e.Err)
}

func (e *CacheError) Unwrap() error {
	return e.Err
}

// Common cache errors
var (
	ErrCacheDisabled = &CacheError{Op: "operation", Err: fmt.Errorf("cache is disabled")}
	ErrKeyTooLarge   = &CacheError{Op: "key", Err: fmt.Errorf("key exceeds maximum size")}
	ErrValueTooLarge = &CacheError{Op: "value", Err: fmt.Errorf("value exceeds maximum size")}
	ErrNotFound      = &CacheError{Op: "get", Err: fmt.Errorf("key not found")}
)
