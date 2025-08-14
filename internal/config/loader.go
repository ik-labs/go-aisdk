package config

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ConfigLoader handles loading and managing application configuration
type ConfigLoader struct {
	secretManager *SecretManager
	configPaths   []string
	environment   string
}

// AppConfig represents the complete application configuration
type AppConfig struct {
	Server        ServerConfig        `yaml:"server" json:"server"`
	Auth          AuthConfig          `yaml:"auth" json:"auth"`
	Routing       RoutingConfig       `yaml:"routing" json:"routing"`
	Cache         CacheConfig         `yaml:"cache" json:"cache"`
	Observability ObservabilityConfig `yaml:"observability" json:"observability"`
	Security      SecurityConfig      `yaml:"security" json:"security"`
	Providers     ProvidersConfig     `yaml:"providers" json:"providers"`
}

// ServerConfig holds HTTP server configuration
type ServerConfig struct {
	Port              string        `yaml:"port" json:"port"`
	Host              string        `yaml:"host" json:"host"`
	ReadTimeout       time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout      time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout       time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout" json:"shutdown_timeout"`
	MaxRequestSize    int64         `yaml:"max_request_size" json:"max_request_size"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval" json:"heartbeat_interval"`
	TLSEnabled        bool          `yaml:"tls_enabled" json:"tls_enabled"`
	TLSCertFile       string        `yaml:"tls_cert_file" json:"tls_cert_file"`
	TLSKeyFile        string        `yaml:"tls_key_file" json:"tls_key_file"`
}

// AuthConfig holds authentication configuration
type AuthConfig struct {
	Enabled            bool          `yaml:"enabled" json:"enabled"`
	HMACSecretKey      string        `yaml:"hmac_secret_key" json:"hmac_secret_key"`
	JWTSecretKey       string        `yaml:"jwt_secret_key" json:"jwt_secret_key"`
	ClockSkewTolerance time.Duration `yaml:"clock_skew_tolerance" json:"clock_skew_tolerance"`
	JWTExpiration      time.Duration `yaml:"jwt_expiration" json:"jwt_expiration"`
	RequireHTTPS       bool          `yaml:"require_https" json:"require_https"`
}

// RoutingConfig holds routing and policy configuration
type RoutingConfig struct {
	DefaultPolicy string                  `yaml:"default_policy" json:"default_policy"`
	Policies      map[string]PolicyConfig `yaml:"policies" json:"policies"`
	PricingFile   string                  `yaml:"pricing_file" json:"pricing_file"`
}

// PolicyConfig defines a routing policy
type PolicyConfig struct {
	Models       []string    `yaml:"models" json:"models"`
	BudgetUSD    float64     `yaml:"budget_usd" json:"budget_usd"`
	MaxLatencyMS int         `yaml:"max_latency_ms" json:"max_latency_ms"`
	FallbackOn   []string    `yaml:"fallback_on" json:"fallback_on"`
	Retry        RetryConfig `yaml:"retry" json:"retry"`
}

// RetryConfig defines retry behavior
type RetryConfig struct {
	MaxAttempts   int           `yaml:"max_attempts" json:"max_attempts"`
	BaseDelay     time.Duration `yaml:"base_delay" json:"base_delay"`
	MaxDelay      time.Duration `yaml:"max_delay" json:"max_delay"`
	JitterPercent float64       `yaml:"jitter_percent" json:"jitter_percent"`
}

// CacheConfig holds caching configuration
type CacheConfig struct {
	Enabled    bool          `yaml:"enabled" json:"enabled"`
	Backend    string        `yaml:"backend" json:"backend"` // memory, redis
	TTL        time.Duration `yaml:"ttl" json:"ttl"`
	MaxSize    int           `yaml:"max_size" json:"max_size"`
	RedisURL   string        `yaml:"redis_url" json:"redis_url"`
	Encryption bool          `yaml:"encryption" json:"encryption"`
}

// ObservabilityConfig holds monitoring configuration
type ObservabilityConfig struct {
	Metrics MetricsConfig `yaml:"metrics" json:"metrics"`
	Tracing TracingConfig `yaml:"tracing" json:"tracing"`
	Logging LoggingConfig `yaml:"logging" json:"logging"`
}

// MetricsConfig holds metrics configuration
type MetricsConfig struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Path    string `yaml:"path" json:"path"`
	Port    string `yaml:"port" json:"port"`
}

// TracingConfig holds tracing configuration
type TracingConfig struct {
	Enabled  bool   `yaml:"enabled" json:"enabled"`
	Endpoint string `yaml:"endpoint" json:"endpoint"`
	Service  string `yaml:"service" json:"service"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level      string `yaml:"level" json:"level"`
	Format     string `yaml:"format" json:"format"`
	RedactPII  bool   `yaml:"redact_pii" json:"redact_pii"`
	LogPrompts bool   `yaml:"log_prompts" json:"log_prompts"`
}

// SecurityConfig holds security-related configuration
type SecurityConfig struct {
	CORS          CORSConfig          `yaml:"cors" json:"cors"`
	RateLimit     RateLimitConfig     `yaml:"rate_limit" json:"rate_limit"`
	Encryption    EncryptionConfig    `yaml:"encryption" json:"encryption"`
	DataRetention DataRetentionConfig `yaml:"data_retention" json:"data_retention"`
}

// CORSConfig holds CORS configuration
type CORSConfig struct {
	Enabled      bool     `yaml:"enabled" json:"enabled"`
	AllowOrigins []string `yaml:"allow_origins" json:"allow_origins"`
	AllowHeaders []string `yaml:"allow_headers" json:"allow_headers"`
	AllowMethods []string `yaml:"allow_methods" json:"allow_methods"`
	MaxAge       int      `yaml:"max_age" json:"max_age"`
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	DefaultConcurrentStreams int `yaml:"default_concurrent_streams" json:"default_concurrent_streams"`
	DefaultDailyQuota        int `yaml:"default_daily_quota" json:"default_daily_quota"`
	BurstSize                int `yaml:"burst_size" json:"burst_size"`
}

// EncryptionConfig holds encryption settings
type EncryptionConfig struct {
	Enabled      bool   `yaml:"enabled" json:"enabled"`
	Algorithm    string `yaml:"algorithm" json:"algorithm"`
	KeyRotation  bool   `yaml:"key_rotation" json:"key_rotation"`
	RotationDays int    `yaml:"rotation_days" json:"rotation_days"`
}

// DataRetentionConfig holds data retention policies
type DataRetentionConfig struct {
	LogRetentionDays   int  `yaml:"log_retention_days" json:"log_retention_days"`
	CacheRetentionDays int  `yaml:"cache_retention_days" json:"cache_retention_days"`
	AuditRetentionDays int  `yaml:"audit_retention_days" json:"audit_retention_days"`
	AutoCleanup        bool `yaml:"auto_cleanup" json:"auto_cleanup"`
}

// ProvidersConfig holds provider-specific configuration
type ProvidersConfig struct {
	OpenAI    ProviderConfig `yaml:"openai" json:"openai"`
	Anthropic ProviderConfig `yaml:"anthropic" json:"anthropic"`
	Cohere    ProviderConfig `yaml:"cohere" json:"cohere"`
	Bedrock   BedrockConfig  `yaml:"bedrock" json:"bedrock"`
	Ollama    OllamaConfig   `yaml:"ollama" json:"ollama"`
}

// ProviderConfig holds generic provider configuration
type ProviderConfig struct {
	Enabled    bool          `yaml:"enabled" json:"enabled"`
	APIKey     string        `yaml:"api_key" json:"api_key"`
	BaseURL    string        `yaml:"base_url" json:"base_url"`
	Timeout    time.Duration `yaml:"timeout" json:"timeout"`
	MaxRetries int           `yaml:"max_retries" json:"max_retries"`
}

// BedrockConfig holds AWS Bedrock specific configuration
type BedrockConfig struct {
	Enabled         bool          `yaml:"enabled" json:"enabled"`
	Region          string        `yaml:"region" json:"region"`
	AccessKeyID     string        `yaml:"access_key_id" json:"access_key_id"`
	SecretAccessKey string        `yaml:"secret_access_key" json:"secret_access_key"`
	SessionToken    string        `yaml:"session_token" json:"session_token"`
	RoleARN         string        `yaml:"role_arn" json:"role_arn"`
	Timeout         time.Duration `yaml:"timeout" json:"timeout"`
}

// OllamaConfig holds Ollama specific configuration
type OllamaConfig struct {
	Enabled bool          `yaml:"enabled" json:"enabled"`
	BaseURL string        `yaml:"base_url" json:"base_url"`
	Timeout time.Duration `yaml:"timeout" json:"timeout"`
}

// NewConfigLoader creates a new configuration loader
func NewConfigLoader(secretManager *SecretManager, configPaths []string) *ConfigLoader {
	if configPaths == nil {
		configPaths = []string{
			"./configs/defaults.yaml",
			"./configs/production.yaml",
			"./configs/local.yaml",
		}
	}

	return &ConfigLoader{
		secretManager: secretManager,
		configPaths:   configPaths,
		environment:   getEnvironment(),
	}
}

// LoadConfig loads the complete application configuration
func (cl *ConfigLoader) LoadConfig(ctx context.Context) (*AppConfig, error) {
	// Start with default configuration
	config := cl.defaultConfig()

	// Load configuration files in order
	for _, path := range cl.configPaths {
		if err := cl.loadConfigFile(path, config); err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("failed to load config file %s: %w", path, err)
			}
			// File doesn't exist, skip it
		}
	}

	// Override with environment variables
	cl.loadEnvironmentOverrides(config)

	// Load secrets from secret manager
	cl.loadSecrets(config)

	// Validate configuration
	if err := cl.validateConfig(config); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return config, nil
}

// defaultConfig returns the default application configuration
func (cl *ConfigLoader) defaultConfig() *AppConfig {
	return &AppConfig{
		Server: ServerConfig{
			Port:              "8080",
			Host:              "0.0.0.0",
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       120 * time.Second,
			ShutdownTimeout:   30 * time.Second,
			MaxRequestSize:    256 * 1024, // 256KB
			HeartbeatInterval: 20 * time.Second,
			TLSEnabled:        false,
		},
		Auth: AuthConfig{
			Enabled:            true,
			ClockSkewTolerance: 2 * time.Minute,
			JWTExpiration:      10 * time.Minute,
			RequireHTTPS:       false, // Set to true in production
		},
		Routing: RoutingConfig{
			DefaultPolicy: "balanced",
			Policies: map[string]PolicyConfig{
				"balanced": {
					Models:       []string{"openai:gpt-4o-mini", "anthropic:claude-3-haiku"},
					BudgetUSD:    10.0,
					MaxLatencyMS: 1500,
					FallbackOn:   []string{"rate_limited", "provider_unavailable", "timeout"},
					Retry: RetryConfig{
						MaxAttempts:   3,
						BaseDelay:     1 * time.Second,
						MaxDelay:      10 * time.Second,
						JitterPercent: 0.1,
					},
				},
			},
			PricingFile: "./configs/pricing.json",
		},
		Cache: CacheConfig{
			Enabled:    true,
			Backend:    "memory",
			TTL:        1 * time.Hour,
			MaxSize:    1000,
			Encryption: false,
		},
		Observability: ObservabilityConfig{
			Metrics: MetricsConfig{
				Enabled: true,
				Path:    "/metrics",
				Port:    "", // Use same port as server
			},
			Tracing: TracingConfig{
				Enabled: false,
				Service: "go-ai-sdk-gateway",
			},
			Logging: LoggingConfig{
				Level:      "info",
				Format:     "json",
				RedactPII:  true,
				LogPrompts: false,
			},
		},
		Security: SecurityConfig{
			CORS: CORSConfig{
				Enabled:      false,
				AllowOrigins: []string{},
				AllowHeaders: []string{"Content-Type", "Authorization", "X-Request-ID", "X-Idempotency-Key"},
				AllowMethods: []string{"GET", "POST", "OPTIONS"},
				MaxAge:       86400, // 24 hours
			},
			RateLimit: RateLimitConfig{
				DefaultConcurrentStreams: 200,
				DefaultDailyQuota:        10000,
				BurstSize:                10,
			},
			Encryption: EncryptionConfig{
				Enabled:      true,
				Algorithm:    "AES-256-GCM",
				KeyRotation:  false,
				RotationDays: 90,
			},
			DataRetention: DataRetentionConfig{
				LogRetentionDays:   30,
				CacheRetentionDays: 7,
				AuditRetentionDays: 365,
				AutoCleanup:        true,
			},
		},
		Providers: ProvidersConfig{
			OpenAI: ProviderConfig{
				Enabled:    true,
				BaseURL:    "https://api.openai.com/v1",
				Timeout:    30 * time.Second,
				MaxRetries: 3,
			},
			Anthropic: ProviderConfig{
				Enabled:    true,
				BaseURL:    "https://api.anthropic.com/v1",
				Timeout:    30 * time.Second,
				MaxRetries: 3,
			},
			Cohere: ProviderConfig{
				Enabled:    false,
				BaseURL:    "https://api.cohere.ai/v1",
				Timeout:    30 * time.Second,
				MaxRetries: 3,
			},
			Bedrock: BedrockConfig{
				Enabled: false,
				Region:  "us-east-1",
				Timeout: 30 * time.Second,
			},
			Ollama: OllamaConfig{
				Enabled: false,
				BaseURL: "http://localhost:11434",
				Timeout: 60 * time.Second,
			},
		},
	}
}

// loadConfigFile loads a single configuration file
func (cl *ConfigLoader) loadConfigFile(path string, config *AppConfig) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse YAML
	if err := yaml.Unmarshal(data, config); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	return nil
}

// loadEnvironmentOverrides loads configuration overrides from environment variables
func (cl *ConfigLoader) loadEnvironmentOverrides(config *AppConfig) {
	// Server configuration
	if port := os.Getenv("PORT"); port != "" {
		config.Server.Port = port
	}
	if host := os.Getenv("HOST"); host != "" {
		config.Server.Host = host
	}
	if timeout := os.Getenv("SERVER_TIMEOUT"); timeout != "" {
		if d, err := time.ParseDuration(timeout); err == nil {
			config.Server.ReadTimeout = d
			config.Server.WriteTimeout = d
		}
	}

	// Auth configuration
	if authEnabled := os.Getenv("AUTH_ENABLED"); authEnabled != "" {
		config.Auth.Enabled = authEnabled == "true"
	}
	if requireHTTPS := os.Getenv("REQUIRE_HTTPS"); requireHTTPS != "" {
		config.Auth.RequireHTTPS = requireHTTPS == "true"
	}

	// CORS configuration
	if corsEnabled := os.Getenv("CORS_ENABLED"); corsEnabled != "" {
		config.Security.CORS.Enabled = corsEnabled == "true"
	}
	if origins := os.Getenv("CORS_ORIGINS"); origins != "" {
		config.Security.CORS.AllowOrigins = strings.Split(origins, ",")
	}

	// Cache configuration
	if cacheEnabled := os.Getenv("CACHE_ENABLED"); cacheEnabled != "" {
		config.Cache.Enabled = cacheEnabled == "true"
	}
	if backend := os.Getenv("CACHE_BACKEND"); backend != "" {
		config.Cache.Backend = backend
	}
	if redisURL := os.Getenv("REDIS_URL"); redisURL != "" {
		config.Cache.RedisURL = redisURL
		config.Cache.Backend = "redis"
	}

	// Logging configuration
	if logLevel := os.Getenv("LOG_LEVEL"); logLevel != "" {
		config.Observability.Logging.Level = strings.ToLower(logLevel)
	}
	if logPrompts := os.Getenv("LOG_PROMPTS"); logPrompts != "" {
		config.Observability.Logging.LogPrompts = logPrompts == "true"
	}

	// Metrics configuration
	if metricsEnabled := os.Getenv("METRICS_ENABLED"); metricsEnabled != "" {
		config.Observability.Metrics.Enabled = metricsEnabled == "true"
	}

	// Tracing configuration
	if tracingEnabled := os.Getenv("TRACING_ENABLED"); tracingEnabled != "" {
		config.Observability.Tracing.Enabled = tracingEnabled == "true"
	}
	if tracingEndpoint := os.Getenv("TRACING_ENDPOINT"); tracingEndpoint != "" {
		config.Observability.Tracing.Endpoint = tracingEndpoint
	}

	// Provider configuration
	if openaiEnabled := os.Getenv("OPENAI_ENABLED"); openaiEnabled != "" {
		config.Providers.OpenAI.Enabled = openaiEnabled == "true"
	}
	if anthropicEnabled := os.Getenv("ANTHROPIC_ENABLED"); anthropicEnabled != "" {
		config.Providers.Anthropic.Enabled = anthropicEnabled == "true"
	}
	if cohereEnabled := os.Getenv("COHERE_ENABLED"); cohereEnabled != "" {
		config.Providers.Cohere.Enabled = cohereEnabled == "true"
	}
	if bedrockEnabled := os.Getenv("BEDROCK_ENABLED"); bedrockEnabled != "" {
		config.Providers.Bedrock.Enabled = bedrockEnabled == "true"
	}
	if bedrockRegion := os.Getenv("AWS_REGION"); bedrockRegion != "" {
		config.Providers.Bedrock.Region = bedrockRegion
	}
	if ollamaEnabled := os.Getenv("OLLAMA_ENABLED"); ollamaEnabled != "" {
		config.Providers.Ollama.Enabled = ollamaEnabled == "true"
	}
	if ollamaURL := os.Getenv("OLLAMA_URL"); ollamaURL != "" {
		config.Providers.Ollama.BaseURL = ollamaURL
	}

	// Rate limiting
	if streams := os.Getenv("MAX_CONCURRENT_STREAMS"); streams != "" {
		if val, err := strconv.Atoi(streams); err == nil {
			config.Security.RateLimit.DefaultConcurrentStreams = val
		}
	}
	if quota := os.Getenv("DAILY_QUOTA"); quota != "" {
		if val, err := strconv.Atoi(quota); err == nil {
			config.Security.RateLimit.DefaultDailyQuota = val
		}
	}
}

// loadSecrets loads secrets from the secret manager
func (cl *ConfigLoader) loadSecrets(config *AppConfig) {
	if cl.secretManager == nil {
		return
	}

	// Load auth secrets
	if hmacKey, exists := cl.secretManager.GetSecret("gateway_hmac_key"); exists {
		config.Auth.HMACSecretKey = hmacKey
	}
	if jwtKey, exists := cl.secretManager.GetSecret("gateway_jwt_key"); exists {
		config.Auth.JWTSecretKey = jwtKey
	}

	// Load provider API keys
	if openaiKey, exists := cl.secretManager.GetSecret("openai_api_key"); exists {
		config.Providers.OpenAI.APIKey = openaiKey
	}
	if anthropicKey, exists := cl.secretManager.GetSecret("anthropic_api_key"); exists {
		config.Providers.Anthropic.APIKey = anthropicKey
	}
	if cohereKey, exists := cl.secretManager.GetSecret("cohere_api_key"); exists {
		config.Providers.Cohere.APIKey = cohereKey
	}

	// Load AWS credentials
	if accessKey, exists := cl.secretManager.GetSecret("aws_access_key_id"); exists {
		config.Providers.Bedrock.AccessKeyID = accessKey
	}
	if secretKey, exists := cl.secretManager.GetSecret("aws_secret_access_key"); exists {
		config.Providers.Bedrock.SecretAccessKey = secretKey
	}

	// Load cache secrets
	if redisURL, exists := cl.secretManager.GetSecret("redis_url"); exists {
		config.Cache.RedisURL = redisURL
	}
}

// validateConfig validates the loaded configuration
func (cl *ConfigLoader) validateConfig(config *AppConfig) error {
	// Validate server configuration
	if config.Server.Port == "" {
		return fmt.Errorf("server port is required")
	}
	if config.Server.ReadTimeout <= 0 {
		return fmt.Errorf("server read timeout must be positive")
	}
	if config.Server.WriteTimeout <= 0 {
		return fmt.Errorf("server write timeout must be positive")
	}

	// Validate auth configuration
	if config.Auth.Enabled {
		if config.Auth.HMACSecretKey == "" {
			return fmt.Errorf("HMAC secret key is required when auth is enabled")
		}
		if config.Auth.JWTSecretKey == "" {
			return fmt.Errorf("JWT secret key is required when auth is enabled")
		}
		if config.Auth.JWTExpiration <= 0 {
			return fmt.Errorf("JWT expiration must be positive")
		}
	}

	// Validate cache configuration
	if config.Cache.Enabled {
		if config.Cache.Backend != "memory" && config.Cache.Backend != "redis" {
			return fmt.Errorf("cache backend must be 'memory' or 'redis'")
		}
		if config.Cache.Backend == "redis" && config.Cache.RedisURL == "" {
			return fmt.Errorf("Redis URL is required when using Redis cache backend")
		}
		if config.Cache.TTL <= 0 {
			return fmt.Errorf("cache TTL must be positive")
		}
	}

	// Validate provider configuration
	enabledProviders := 0
	if config.Providers.OpenAI.Enabled {
		if config.Providers.OpenAI.APIKey == "" {
			return fmt.Errorf("OpenAI API key is required when OpenAI is enabled")
		}
		enabledProviders++
	}
	if config.Providers.Anthropic.Enabled {
		if config.Providers.Anthropic.APIKey == "" {
			return fmt.Errorf("Anthropic API key is required when Anthropic is enabled")
		}
		enabledProviders++
	}
	if config.Providers.Cohere.Enabled {
		if config.Providers.Cohere.APIKey == "" {
			return fmt.Errorf("Cohere API key is required when Cohere is enabled")
		}
		enabledProviders++
	}
	if config.Providers.Bedrock.Enabled {
		if config.Providers.Bedrock.AccessKeyID == "" || config.Providers.Bedrock.SecretAccessKey == "" {
			return fmt.Errorf("AWS credentials are required when Bedrock is enabled")
		}
		enabledProviders++
	}
	if config.Providers.Ollama.Enabled {
		enabledProviders++
	}

	if enabledProviders == 0 {
		return fmt.Errorf("at least one provider must be enabled")
	}

	// Validate routing configuration
	if config.Routing.DefaultPolicy == "" {
		return fmt.Errorf("default routing policy is required")
	}
	if _, exists := config.Routing.Policies[config.Routing.DefaultPolicy]; !exists {
		return fmt.Errorf("default policy %q not found in policies", config.Routing.DefaultPolicy)
	}

	return nil
}

// getEnvironment returns the current environment
func getEnvironment() string {
	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		env = os.Getenv("ENV")
	}
	if env == "" {
		env = "development"
	}
	return strings.ToLower(env)
}

// GetTenantConfig loads configuration for a specific tenant
func (cl *ConfigLoader) GetTenantConfig(tenantID string, baseConfig *AppConfig) (*AppConfig, error) {
	if cl.secretManager == nil {
		return baseConfig, nil
	}

	// Create a copy of the base configuration
	tenantConfig := *baseConfig

	// Override provider keys with tenant-specific keys
	if key, exists := cl.secretManager.GetTenantSecret(tenantID, "openai"); exists {
		tenantConfig.Providers.OpenAI.APIKey = key
	}
	if key, exists := cl.secretManager.GetTenantSecret(tenantID, "anthropic"); exists {
		tenantConfig.Providers.Anthropic.APIKey = key
	}
	if key, exists := cl.secretManager.GetTenantSecret(tenantID, "cohere"); exists {
		tenantConfig.Providers.Cohere.APIKey = key
	}
	if key, exists := cl.secretManager.GetTenantSecret(tenantID, "aws_access_key_id"); exists {
		tenantConfig.Providers.Bedrock.AccessKeyID = key
	}
	if key, exists := cl.secretManager.GetTenantSecret(tenantID, "aws_secret_access_key"); exists {
		tenantConfig.Providers.Bedrock.SecretAccessKey = key
	}

	return &tenantConfig, nil
}

// RedactConfig returns a copy of the configuration with secrets redacted
func (cl *ConfigLoader) RedactConfig(config *AppConfig) *AppConfig {
	if cl.secretManager == nil {
		return config
	}

	// Create a deep copy
	redacted := *config

	// Redact secrets
	redacted.Auth.HMACSecretKey = cl.secretManager.RedactSecrets(config.Auth.HMACSecretKey)
	redacted.Auth.JWTSecretKey = cl.secretManager.RedactSecrets(config.Auth.JWTSecretKey)
	redacted.Providers.OpenAI.APIKey = cl.secretManager.RedactSecrets(config.Providers.OpenAI.APIKey)
	redacted.Providers.Anthropic.APIKey = cl.secretManager.RedactSecrets(config.Providers.Anthropic.APIKey)
	redacted.Providers.Cohere.APIKey = cl.secretManager.RedactSecrets(config.Providers.Cohere.APIKey)
	redacted.Providers.Bedrock.AccessKeyID = cl.secretManager.RedactSecrets(config.Providers.Bedrock.AccessKeyID)
	redacted.Providers.Bedrock.SecretAccessKey = cl.secretManager.RedactSecrets(config.Providers.Bedrock.SecretAccessKey)
	redacted.Cache.RedisURL = cl.secretManager.RedactSecrets(config.Cache.RedisURL)

	return &redacted
}
