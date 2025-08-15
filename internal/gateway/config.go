package gateway

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/example/go-ai-sdk/internal/cache"
	"github.com/example/go-ai-sdk/internal/streaming"
)

// Config holds the complete gateway server configuration
type Config struct {
	// Server configuration
	Port              string        `yaml:"port" json:"port"`
	ReadTimeout       time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout      time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout       time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout" json:"shutdown_timeout"`
	MaxRequestSize    int64         `yaml:"max_request_size" json:"max_request_size"`
	MaxResponseSize   int64         `yaml:"max_response_size" json:"max_response_size"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval" json:"heartbeat_interval"`

	// Component configurations
	StreamConfig  streaming.StreamManagerConfig `yaml:"stream_config" json:"stream_config"`
	CORS          CORSConfig                    `yaml:"cors" json:"cors"`
	Auth          AuthConfig                    `yaml:"auth" json:"auth"`
	Cache         CacheConfig                   `yaml:"cache" json:"cache"`
	RateLimit     RateLimitConfig               `yaml:"rate_limit" json:"rate_limit"`
	Observability ObservabilityConfig           `yaml:"observability" json:"observability"`
	Security      SecurityConfig                `yaml:"security" json:"security"`
	Routing       RoutingConfig                 `yaml:"routing" json:"routing"`
}

// AuthConfig holds authentication configuration
type AuthConfig struct {
	Enabled            bool          `yaml:"enabled" json:"enabled"`
	HMACSecretKey      string        `yaml:"hmac_secret_key" json:"hmac_secret_key"`
	JWTSecretKey       string        `yaml:"jwt_secret_key" json:"jwt_secret_key"`
	JWTExpiration      time.Duration `yaml:"jwt_expiration" json:"jwt_expiration"`
	ClockSkewTolerance time.Duration `yaml:"clock_skew_tolerance" json:"clock_skew_tolerance"`
	RequireHTTPS       bool          `yaml:"require_https" json:"require_https"`
}

// CORSConfig holds CORS configuration
type CORSConfig struct {
	Enabled          bool     `yaml:"enabled" json:"enabled"`
	AllowOrigins     []string `yaml:"allow_origins" json:"allow_origins"`
	AllowHeaders     []string `yaml:"allow_headers" json:"allow_headers"`
	AllowMethods     []string `yaml:"allow_methods" json:"allow_methods"`
	AllowCredentials bool     `yaml:"allow_credentials" json:"allow_credentials"`
	MaxAge           int      `yaml:"max_age" json:"max_age"`
}

// CacheConfig holds caching configuration
type CacheConfig struct {
	Enabled      bool               `yaml:"enabled" json:"enabled"`
	Backend      string             `yaml:"backend" json:"backend"` // "memory" or "redis"
	TTL          time.Duration      `yaml:"ttl" json:"ttl"`
	MaxSize      int                `yaml:"max_size" json:"max_size"`
	RedisConfig  cache.RedisConfig  `yaml:"redis" json:"redis"`
	MemoryConfig cache.MemoryConfig `yaml:"memory" json:"memory"`
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	DefaultConcurrentStreams int           `yaml:"default_concurrent_streams" json:"default_concurrent_streams"`
	DefaultDailyQuota        int           `yaml:"default_daily_quota" json:"default_daily_quota"`
	BurstSize                int           `yaml:"burst_size" json:"burst_size"`
	WindowSize               time.Duration `yaml:"window_size" json:"window_size"`
	CleanupInterval          time.Duration `yaml:"cleanup_interval" json:"cleanup_interval"`
}

// ObservabilityConfig holds observability configuration
type ObservabilityConfig struct {
	Metrics MetricsConfig `yaml:"metrics" json:"metrics"`
	Tracing TracingConfig `yaml:"tracing" json:"tracing"`
	Logging LoggingConfig `yaml:"logging" json:"logging"`
}

// MetricsConfig holds metrics configuration
type MetricsConfig struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Path    string `yaml:"path" json:"path"`
	Port    string `yaml:"port" json:"port"` // Optional separate metrics port
}

// TracingConfig holds tracing configuration
type TracingConfig struct {
	Enabled      bool          `yaml:"enabled" json:"enabled"`
	Endpoint     string        `yaml:"endpoint" json:"endpoint"`
	ServiceName  string        `yaml:"service_name" json:"service_name"`
	SampleRate   float64       `yaml:"sample_rate" json:"sample_rate"`
	BatchTimeout time.Duration `yaml:"batch_timeout" json:"batch_timeout"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level      string `yaml:"level" json:"level"`
	Format     string `yaml:"format" json:"format"` // "json" or "text"
	RedactPII  bool   `yaml:"redact_pii" json:"redact_pii"`
	LogPrompts bool   `yaml:"log_prompts" json:"log_prompts"`
	OutputFile string `yaml:"output_file" json:"output_file"` // Optional file output
}

// SecurityConfig holds security configuration
type SecurityConfig struct {
	TLSEnabled     bool     `yaml:"tls_enabled" json:"tls_enabled"`
	TLSCertFile    string   `yaml:"tls_cert_file" json:"tls_cert_file"`
	TLSKeyFile     string   `yaml:"tls_key_file" json:"tls_key_file"`
	TrustedProxies []string `yaml:"trusted_proxies" json:"trusted_proxies"`
	MaxHeaderSize  int      `yaml:"max_header_size" json:"max_header_size"`
}

// RoutingConfig holds routing configuration
type RoutingConfig struct {
	DefaultPolicy string                 `yaml:"default_policy" json:"default_policy"`
	PoliciesFile  string                 `yaml:"policies_file" json:"policies_file"`
	PricingFile   string                 `yaml:"pricing_file" json:"pricing_file"`
	HotReload     bool                   `yaml:"hot_reload" json:"hot_reload"`
	Policies      map[string]interface{} `yaml:"policies" json:"policies"` // Dynamic policy definitions
}

// DefaultConfig returns default server configuration
func DefaultConfig() *Config {
	return &Config{
		// Server defaults
		Port:              "8080",
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ShutdownTimeout:   30 * time.Second,
		MaxRequestSize:    256 * 1024,  // 256KB
		MaxResponseSize:   1024 * 1024, // 1MB
		HeartbeatInterval: 20 * time.Second,

		// Component defaults
		StreamConfig: streaming.DefaultStreamManagerConfig(),

		CORS: CORSConfig{
			Enabled:          false,
			AllowOrigins:     []string{},
			AllowHeaders:     []string{"Content-Type", "Authorization", "X-Request-ID", "X-Idempotency-Key", "X-Timestamp", "X-Event-Stream-Version"},
			AllowMethods:     []string{"GET", "POST", "OPTIONS"},
			AllowCredentials: true,
			MaxAge:           86400, // 24 hours
		},

		Auth: AuthConfig{
			Enabled:            true,
			HMACSecretKey:      "", // Must be set via environment
			JWTSecretKey:       "", // Must be set via environment
			JWTExpiration:      10 * time.Minute,
			ClockSkewTolerance: 2 * time.Minute,
			RequireHTTPS:       false, // Allow HTTP for development
		},

		Cache: CacheConfig{
			Enabled:      true,
			Backend:      "memory",
			TTL:          1 * time.Hour,
			MaxSize:      1000,
			RedisConfig:  cache.DefaultRedisConfig(),
			MemoryConfig: cache.DefaultMemoryConfig(),
		},

		RateLimit: RateLimitConfig{
			DefaultConcurrentStreams: 200,
			DefaultDailyQuota:        10000,
			BurstSize:                10,
			WindowSize:               time.Minute,
			CleanupInterval:          5 * time.Minute,
		},

		Observability: ObservabilityConfig{
			Metrics: MetricsConfig{
				Enabled: true,
				Path:    "/metrics",
				Port:    "", // Use same port as main server
			},
			Tracing: TracingConfig{
				Enabled:      false,
				Endpoint:     "",
				ServiceName:  "go-ai-sdk-gateway",
				SampleRate:   0.1,
				BatchTimeout: 5 * time.Second,
			},
			Logging: LoggingConfig{
				Level:      "info",
				Format:     "json",
				RedactPII:  true,
				LogPrompts: false,
				OutputFile: "", // stdout by default
			},
		},

		Security: SecurityConfig{
			TLSEnabled:     false,
			TLSCertFile:    "",
			TLSKeyFile:     "",
			TrustedProxies: []string{},
			MaxHeaderSize:  1024 * 1024, // 1MB
		},

		Routing: RoutingConfig{
			DefaultPolicy: "balanced",
			PoliciesFile:  "configs/routing.yaml",
			PricingFile:   "configs/pricing.json",
			HotReload:     true,
			Policies:      make(map[string]interface{}),
		},
	}
}

// LoadFromYAML loads configuration from YAML bytes
func (c *Config) LoadFromYAML(data []byte) error {
	return yaml.Unmarshal(data, c)
}

// LoadFromFile loads configuration from a file
func (c *Config) LoadFromFile(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	return c.LoadFromYAML(data)
}

// LoadFromEnvironment loads configuration from environment variables
func (c *Config) LoadFromEnvironment() error {
	// Server configuration
	if port := os.Getenv("PORT"); port != "" {
		c.Port = port
	}

	if timeout := os.Getenv("REQUEST_TIMEOUT"); timeout != "" {
		if d, err := time.ParseDuration(timeout); err == nil {
			c.ReadTimeout = d
			c.WriteTimeout = d
		}
	}

	if timeout := os.Getenv("IDLE_TIMEOUT"); timeout != "" {
		if d, err := time.ParseDuration(timeout); err == nil {
			c.IdleTimeout = d
		}
	}

	if size := os.Getenv("MAX_REQUEST_SIZE"); size != "" {
		if s, err := strconv.ParseInt(size, 10, 64); err == nil {
			c.MaxRequestSize = s
		}
	}

	if size := os.Getenv("MAX_RESPONSE_SIZE"); size != "" {
		if s, err := strconv.ParseInt(size, 10, 64); err == nil {
			c.MaxResponseSize = s
		}
	}

	if interval := os.Getenv("SSE_HEARTBEAT_INTERVAL"); interval != "" {
		if d, err := time.ParseDuration(interval); err == nil {
			c.HeartbeatInterval = d
		}
	}

	// Authentication configuration
	if hmacKey := os.Getenv("GATEWAY_HMAC_KEY"); hmacKey != "" {
		c.Auth.HMACSecretKey = hmacKey
	}

	if jwtKey := os.Getenv("GATEWAY_JWT_SECRET"); jwtKey != "" {
		c.Auth.JWTSecretKey = jwtKey
	}

	if authEnabled := os.Getenv("AUTH_ENABLED"); authEnabled != "" {
		c.Auth.Enabled = authEnabled == "true"
	}

	if jwtExp := os.Getenv("JWT_EXPIRATION"); jwtExp != "" {
		if d, err := time.ParseDuration(jwtExp); err == nil {
			c.Auth.JWTExpiration = d
		}
	}

	if clockSkew := os.Getenv("HMAC_CLOCK_SKEW_TOLERANCE"); clockSkew != "" {
		if d, err := time.ParseDuration(clockSkew); err == nil {
			c.Auth.ClockSkewTolerance = d
		}
	}

	// CORS configuration
	if corsEnabled := os.Getenv("CORS_ENABLED"); corsEnabled == "true" {
		c.CORS.Enabled = true

		if origins := os.Getenv("CORS_ALLOWED_ORIGINS"); origins != "" {
			c.CORS.AllowOrigins = strings.Split(origins, ",")
			for i, origin := range c.CORS.AllowOrigins {
				c.CORS.AllowOrigins[i] = strings.TrimSpace(origin)
			}
		}

		if headers := os.Getenv("CORS_ALLOWED_HEADERS"); headers != "" {
			c.CORS.AllowHeaders = strings.Split(headers, ",")
			for i, header := range c.CORS.AllowHeaders {
				c.CORS.AllowHeaders[i] = strings.TrimSpace(header)
			}
		}

		if methods := os.Getenv("CORS_ALLOWED_METHODS"); methods != "" {
			c.CORS.AllowMethods = strings.Split(methods, ",")
			for i, method := range c.CORS.AllowMethods {
				c.CORS.AllowMethods[i] = strings.TrimSpace(method)
			}
		}

		if credentials := os.Getenv("CORS_ALLOW_CREDENTIALS"); credentials != "" {
			c.CORS.AllowCredentials = credentials == "true"
		}

		if maxAge := os.Getenv("CORS_MAX_AGE"); maxAge != "" {
			if age, err := strconv.Atoi(maxAge); err == nil {
				c.CORS.MaxAge = age
			}
		}
	}

	// Cache configuration
	if cacheEnabled := os.Getenv("CACHE_ENABLED"); cacheEnabled != "" {
		c.Cache.Enabled = cacheEnabled == "true"
	}

	if backend := os.Getenv("CACHE_BACKEND"); backend != "" {
		c.Cache.Backend = backend
	}

	if ttl := os.Getenv("CACHE_TTL"); ttl != "" {
		if d, err := time.ParseDuration(ttl); err == nil {
			c.Cache.TTL = d
		}
	}

	if redisURL := os.Getenv("REDIS_URL"); redisURL != "" {
		c.Cache.RedisConfig.URL = redisURL
	}

	// Rate limiting configuration
	if streams := os.Getenv("DEFAULT_CONCURRENT_STREAMS"); streams != "" {
		if s, err := strconv.Atoi(streams); err == nil {
			c.RateLimit.DefaultConcurrentStreams = s
		}
	}

	if quota := os.Getenv("DEFAULT_DAILY_QUOTA"); quota != "" {
		if q, err := strconv.Atoi(quota); err == nil {
			c.RateLimit.DefaultDailyQuota = q
		}
	}

	// Observability configuration
	if metricsEnabled := os.Getenv("METRICS_ENABLED"); metricsEnabled != "" {
		c.Observability.Metrics.Enabled = metricsEnabled == "true"
	}

	if tracingEnabled := os.Getenv("TRACING_ENABLED"); tracingEnabled != "" {
		c.Observability.Tracing.Enabled = tracingEnabled == "true"
	}

	if tracingEndpoint := os.Getenv("TRACING_ENDPOINT"); tracingEndpoint != "" {
		c.Observability.Tracing.Endpoint = tracingEndpoint
	}

	if logLevel := os.Getenv("LOG_LEVEL"); logLevel != "" {
		c.Observability.Logging.Level = logLevel
	}

	if logFormat := os.Getenv("LOG_FORMAT"); logFormat != "" {
		c.Observability.Logging.Format = logFormat
	}

	if logPrompts := os.Getenv("LOG_PROMPTS"); logPrompts != "" {
		c.Observability.Logging.LogPrompts = logPrompts == "true"
	}

	// Security configuration
	if tlsEnabled := os.Getenv("TLS_ENABLED"); tlsEnabled == "true" {
		c.Security.TLSEnabled = true
		c.Security.TLSCertFile = os.Getenv("TLS_CERT_FILE")
		c.Security.TLSKeyFile = os.Getenv("TLS_KEY_FILE")
	}

	// Routing configuration
	if defaultPolicy := os.Getenv("DEFAULT_ROUTING_POLICY"); defaultPolicy != "" {
		c.Routing.DefaultPolicy = defaultPolicy
	}

	if policiesFile := os.Getenv("ROUTING_POLICIES_FILE"); policiesFile != "" {
		c.Routing.PoliciesFile = policiesFile
	}

	if pricingFile := os.Getenv("PRICING_FILE"); pricingFile != "" {
		c.Routing.PricingFile = pricingFile
	}

	return nil
}

// Validate validates the configuration
func (c *Config) Validate() error {
	var errors []string

	// Validate server configuration
	if c.Port == "" {
		errors = append(errors, "port cannot be empty")
	}

	if c.ReadTimeout <= 0 {
		errors = append(errors, "read_timeout must be positive")
	}

	if c.WriteTimeout <= 0 {
		errors = append(errors, "write_timeout must be positive")
	}

	if c.MaxRequestSize <= 0 {
		errors = append(errors, "max_request_size must be positive")
	}

	if c.MaxResponseSize <= 0 {
		errors = append(errors, "max_response_size must be positive")
	}

	// Validate authentication configuration
	if c.Auth.Enabled {
		if c.Auth.HMACSecretKey == "" {
			errors = append(errors, "hmac_secret_key is required when auth is enabled")
		} else if len(c.Auth.HMACSecretKey) < 32 {
			errors = append(errors, "hmac_secret_key must be at least 32 characters")
		}

		if c.Auth.JWTSecretKey == "" {
			errors = append(errors, "jwt_secret_key is required when auth is enabled")
		} else if len(c.Auth.JWTSecretKey) < 32 {
			errors = append(errors, "jwt_secret_key must be at least 32 characters")
		}

		if c.Auth.JWTExpiration <= 0 {
			errors = append(errors, "jwt_expiration must be positive")
		}

		if c.Auth.ClockSkewTolerance < 0 {
			errors = append(errors, "clock_skew_tolerance cannot be negative")
		}
	}

	// Validate CORS configuration
	if c.CORS.Enabled && len(c.CORS.AllowOrigins) == 0 {
		errors = append(errors, "cors_allowed_origins must be specified when CORS is enabled")
	}

	// Validate cache configuration
	if c.Cache.Enabled {
		if c.Cache.Backend != "memory" && c.Cache.Backend != "redis" {
			errors = append(errors, "cache_backend must be 'memory' or 'redis'")
		}

		if c.Cache.TTL <= 0 {
			errors = append(errors, "cache_ttl must be positive")
		}
	}

	// Validate rate limiting configuration
	if c.RateLimit.DefaultConcurrentStreams <= 0 {
		errors = append(errors, "default_concurrent_streams must be positive")
	}

	if c.RateLimit.DefaultDailyQuota <= 0 {
		errors = append(errors, "default_daily_quota must be positive")
	}

	// Validate observability configuration
	validLogLevels := []string{"debug", "info", "warn", "error"}
	validLevel := false
	for _, level := range validLogLevels {
		if c.Observability.Logging.Level == level {
			validLevel = true
			break
		}
	}
	if !validLevel {
		errors = append(errors, "log_level must be one of: debug, info, warn, error")
	}

	if c.Observability.Logging.Format != "json" && c.Observability.Logging.Format != "text" {
		errors = append(errors, "log_format must be 'json' or 'text'")
	}

	// Validate TLS configuration
	if c.Security.TLSEnabled {
		if c.Security.TLSCertFile == "" {
			errors = append(errors, "tls_cert_file is required when TLS is enabled")
		}
		if c.Security.TLSKeyFile == "" {
			errors = append(errors, "tls_key_file is required when TLS is enabled")
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed:\n  - %s", strings.Join(errors, "\n  - "))
	}

	return nil
}

// ToYAML converts the configuration to YAML format
func (c *Config) ToYAML() ([]byte, error) {
	return yaml.Marshal(c)
}

// Clone creates a deep copy of the configuration
func (c *Config) Clone() *Config {
	// Simple approach: marshal to YAML and unmarshal back
	data, err := c.ToYAML()
	if err != nil {
		return DefaultConfig() // Fallback to default
	}

	clone := &Config{}
	if err := clone.LoadFromYAML(data); err != nil {
		return DefaultConfig() // Fallback to default
	}

	return clone
}
