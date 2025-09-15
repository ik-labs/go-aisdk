package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ValidationError represents a configuration validation error
type ValidationError struct {
	Field   string
	Value   interface{}
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("validation error for field '%s': %s (value: %v)", e.Field, e.Message, e.Value)
}

// ValidationErrors represents multiple validation errors
type ValidationErrors []ValidationError

func (e ValidationErrors) Error() string {
	if len(e) == 0 {
		return "no validation errors"
	}

	var messages []string
	for _, err := range e {
		messages = append(messages, err.Error())
	}
	return fmt.Sprintf("configuration validation failed:\n  - %s", strings.Join(messages, "\n  - "))
}

// ConfigValidator validates configuration values
type ConfigValidator struct {
	errors ValidationErrors
}

// NewConfigValidator creates a new configuration validator
func NewConfigValidator() *ConfigValidator {
	return &ConfigValidator{
		errors: make(ValidationErrors, 0),
	}
}

// ValidateEnvironment validates all required environment variables and configuration
func (v *ConfigValidator) ValidateEnvironment() error {
	// Validate server configuration
	v.validatePort()
	v.validateTimeouts()
	v.validateSizeLimits()

	// Validate authentication
	v.validateAuthConfig()

	// Validate provider keys
	v.validateProviderKeys()

	// Validate cache configuration
	v.validateCacheConfig()

	// Validate CORS configuration
	v.validateCORSConfig()

	// Validate observability configuration
	v.validateObservabilityConfig()

	if len(v.errors) > 0 {
		return v.errors
	}

	return nil
}

// validatePort validates the server port configuration
func (v *ConfigValidator) validatePort() {
	portStr := os.Getenv("PORT")
	if portStr == "" {
		portStr = "8080" // Default port
	}

	port, err := strconv.Atoi(portStr)
	if err != nil {
		v.errors = append(v.errors, ValidationError{
			Field:   "PORT",
			Value:   portStr,
			Message: "must be a valid integer",
		})
		return
	}

	if port < 1 || port > 65535 {
		v.errors = append(v.errors, ValidationError{
			Field:   "PORT",
			Value:   port,
			Message: "must be between 1 and 65535",
		})
	}
}

// validateTimeouts validates timeout configurations
func (v *ConfigValidator) validateTimeouts() {
	timeoutFields := map[string]string{
		"REQUEST_TIMEOUT":        "30s",
		"SSE_HEARTBEAT_INTERVAL": "20s",
		"IDLE_TIMEOUT":           "120s",
	}

	for field, defaultValue := range timeoutFields {
		value := os.Getenv(field)
		if value == "" {
			value = defaultValue
		}

		if _, err := time.ParseDuration(value); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   field,
				Value:   value,
				Message: "must be a valid duration (e.g., '30s', '5m')",
			})
		}
	}
}

// validateSizeLimits validates size limit configurations
func (v *ConfigValidator) validateSizeLimits() {
	sizeLimits := map[string]struct {
		defaultValue int64
		minValue     int64
		maxValue     int64
	}{
		"MAX_REQUEST_SIZE":  {262144, 1024, 10 * 1024 * 1024},   // 256KB default, 1KB-10MB range
		"MAX_RESPONSE_SIZE": {1048576, 1024, 100 * 1024 * 1024}, // 1MB default, 1KB-100MB range
	}

	for field, limits := range sizeLimits {
		valueStr := os.Getenv(field)
		if valueStr == "" {
			continue // Use default
		}

		value, err := strconv.ParseInt(valueStr, 10, 64)
		if err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   field,
				Value:   valueStr,
				Message: "must be a valid integer",
			})
			continue
		}

		if value < limits.minValue || value > limits.maxValue {
			v.errors = append(v.errors, ValidationError{
				Field:   field,
				Value:   value,
				Message: fmt.Sprintf("must be between %d and %d bytes", limits.minValue, limits.maxValue),
			})
		}
	}
}

// validateAuthConfig validates authentication configuration
func (v *ConfigValidator) validateAuthConfig() {
	// HMAC key validation
	hmacKey := os.Getenv("GATEWAY_HMAC_KEY")
	if hmacKey != "" {
		if len(hmacKey) < 32 {
			v.errors = append(v.errors, ValidationError{
				Field:   "GATEWAY_HMAC_KEY",
				Value:   "[REDACTED]",
				Message: "must be at least 32 characters long for security",
			})
		}
	}

	// JWT secret validation
	jwtSecret := os.Getenv("GATEWAY_JWT_SECRET")
	if jwtSecret != "" {
		if len(jwtSecret) < 32 {
			v.errors = append(v.errors, ValidationError{
				Field:   "GATEWAY_JWT_SECRET",
				Value:   "[REDACTED]",
				Message: "must be at least 32 characters long for security",
			})
		}
	}

	// Clock skew tolerance
	if clockSkew := os.Getenv("HMAC_CLOCK_SKEW_TOLERANCE"); clockSkew != "" {
		if duration, err := time.ParseDuration(clockSkew); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "HMAC_CLOCK_SKEW_TOLERANCE",
				Value:   clockSkew,
				Message: "must be a valid duration",
			})
		} else if duration > 10*time.Minute {
			v.errors = append(v.errors, ValidationError{
				Field:   "HMAC_CLOCK_SKEW_TOLERANCE",
				Value:   clockSkew,
				Message: "should not exceed 10 minutes for security",
			})
		}
	}
}

// validateProviderKeys validates provider API key formats
func (v *ConfigValidator) validateProviderKeys() {
	providerValidations := map[string]func(string) bool{
		"OPENAI_API_KEY":    validateOpenAIKey,
		"ANTHROPIC_API_KEY": validateAnthropicKey,
		"COHERE_API_KEY":    validateCohereKey,
	}

	for envVar, validator := range providerValidations {
		if key := os.Getenv(envVar); key != "" {
			if !validator(key) {
				v.errors = append(v.errors, ValidationError{
					Field:   envVar,
					Value:   "[REDACTED]",
					Message: "invalid API key format",
				})
			}
		}
	}

	// AWS credentials validation
	awsAccessKey := os.Getenv("AWS_ACCESS_KEY_ID")
	awsSecretKey := os.Getenv("AWS_SECRET_ACCESS_KEY")

	if (awsAccessKey != "" && awsSecretKey == "") || (awsAccessKey == "" && awsSecretKey != "") {
		v.errors = append(v.errors, ValidationError{
			Field:   "AWS_CREDENTIALS",
			Value:   "[REDACTED]",
			Message: "both AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be provided together",
		})
	}

	if awsAccessKey != "" && !validateAWSAccessKey(awsAccessKey) {
		v.errors = append(v.errors, ValidationError{
			Field:   "AWS_ACCESS_KEY_ID",
			Value:   "[REDACTED]",
			Message: "invalid AWS access key format",
		})
	}
}

// validateCacheConfig validates cache configuration
func (v *ConfigValidator) validateCacheConfig() {
	// Redis URL validation
	if redisURL := os.Getenv("REDIS_URL"); redisURL != "" {
		if _, err := url.Parse(redisURL); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "REDIS_URL",
				Value:   redisURL,
				Message: "must be a valid URL",
			})
		}
	}

	// Cache TTL validation
	if cacheTTL := os.Getenv("CACHE_TTL"); cacheTTL != "" {
		if duration, err := time.ParseDuration(cacheTTL); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "CACHE_TTL",
				Value:   cacheTTL,
				Message: "must be a valid duration",
			})
		} else if duration < time.Minute {
			v.errors = append(v.errors, ValidationError{
				Field:   "CACHE_TTL",
				Value:   cacheTTL,
				Message: "should be at least 1 minute for effectiveness",
			})
		}
	}
}

// validateCORSConfig validates CORS configuration
func (v *ConfigValidator) validateCORSConfig() {
	if corsEnabled := os.Getenv("CORS_ENABLED"); corsEnabled == "true" {
		// Validate allowed origins
		if origins := os.Getenv("CORS_ALLOWED_ORIGINS"); origins != "" {
			originList := strings.Split(origins, ",")
			for _, origin := range originList {
				origin = strings.TrimSpace(origin)
				if origin != "*" {
					if _, err := url.Parse(origin); err != nil {
						v.errors = append(v.errors, ValidationError{
							Field:   "CORS_ALLOWED_ORIGINS",
							Value:   origin,
							Message: "must be a valid URL or '*'",
						})
					}
				}
			}
		}

		// Validate max age
		if maxAge := os.Getenv("CORS_MAX_AGE"); maxAge != "" {
			if age, err := strconv.Atoi(maxAge); err != nil {
				v.errors = append(v.errors, ValidationError{
					Field:   "CORS_MAX_AGE",
					Value:   maxAge,
					Message: "must be a valid integer (seconds)",
				})
			} else if age < 0 || age > 86400*7 { // Max 7 days
				v.errors = append(v.errors, ValidationError{
					Field:   "CORS_MAX_AGE",
					Value:   age,
					Message: "must be between 0 and 604800 seconds (7 days)",
				})
			}
		}
	}
}

// validateObservabilityConfig validates observability configuration
func (v *ConfigValidator) validateObservabilityConfig() {
	// Log level validation
	if logLevel := os.Getenv("LOG_LEVEL"); logLevel != "" {
		validLevels := []string{"debug", "info", "warn", "error"}
		valid := false
		for _, level := range validLevels {
			if strings.ToLower(logLevel) == level {
				valid = true
				break
			}
		}
		if !valid {
			v.errors = append(v.errors, ValidationError{
				Field:   "LOG_LEVEL",
				Value:   logLevel,
				Message: "must be one of: debug, info, warn, error",
			})
		}
	}

	// Tracing endpoint validation
	if tracingEndpoint := os.Getenv("TRACING_ENDPOINT"); tracingEndpoint != "" {
		if _, err := url.Parse(tracingEndpoint); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "TRACING_ENDPOINT",
				Value:   tracingEndpoint,
				Message: "must be a valid URL",
			})
		}
	}

	// Rate limiting validation
	if concurrentStreams := os.Getenv("DEFAULT_CONCURRENT_STREAMS"); concurrentStreams != "" {
		if streams, err := strconv.Atoi(concurrentStreams); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "DEFAULT_CONCURRENT_STREAMS",
				Value:   concurrentStreams,
				Message: "must be a valid integer",
			})
		} else if streams < 1 || streams > 10000 {
			v.errors = append(v.errors, ValidationError{
				Field:   "DEFAULT_CONCURRENT_STREAMS",
				Value:   streams,
				Message: "must be between 1 and 10000",
			})
		}
	}

	if dailyQuota := os.Getenv("DEFAULT_DAILY_QUOTA"); dailyQuota != "" {
		if quota, err := strconv.Atoi(dailyQuota); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "DEFAULT_DAILY_QUOTA",
				Value:   dailyQuota,
				Message: "must be a valid integer",
			})
		} else if quota < 1 {
			v.errors = append(v.errors, ValidationError{
				Field:   "DEFAULT_DAILY_QUOTA",
				Value:   quota,
				Message: "must be greater than 0",
			})
		}
	}
}

// Provider key validation functions
func validateOpenAIKey(key string) bool {
	// OpenAI keys can be:
	// 1. Legacy format: sk-[A-Za-z0-9]{48+}
	// 2. Project format: sk-proj-[A-Za-z0-9]{20+}
	legacyFormat, _ := regexp.MatchString(`^sk-[A-Za-z0-9]{48,}$`, key)
	projectFormat, _ := regexp.MatchString(`^sk-proj-[A-Za-z0-9\-_]{20,}$`, key)
	return legacyFormat || projectFormat
}

func validateAnthropicKey(key string) bool {
	// Anthropic keys start with "sk-ant-" and are followed by characters
	matched, _ := regexp.MatchString(`^sk-ant-[A-Za-z0-9\-_]{20,}$`, key)
	return matched
}

func validateCohereKey(key string) bool {
	// Cohere keys are typically 40+ character alphanumeric strings
	matched, _ := regexp.MatchString(`^[A-Za-z0-9]{32,}$`, key)
	return matched
}

func validateAWSAccessKey(key string) bool {
	// AWS access keys start with "AKIA" followed by 16 characters
	matched, _ := regexp.MatchString(`^AKIA[0-9A-Z]{16}$`, key)
	return matched
}

// ValidateStartupChecks performs startup validation checks
func ValidateStartupChecks() error {
	validator := NewConfigValidator()

	// Check if we can write to required directories
	if err := validator.validateWritableDirectories(); err != nil {
		return fmt.Errorf("directory validation failed: %w", err)
	}

	// Validate environment configuration
	if err := validator.ValidateEnvironment(); err != nil {
		return fmt.Errorf("environment validation failed: %w", err)
	}

	return nil
}

// validateWritableDirectories checks if required directories are writable
func (v *ConfigValidator) validateWritableDirectories() error {
	requiredDirs := []string{
		"./logs",   // For log files if file logging is enabled
		"./vaults", // For tenant vault storage
		"./tmp",    // For temporary files
	}

	for _, dir := range requiredDirs {
		// Create directory if it doesn't exist
		if err := os.MkdirAll(dir, 0755); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "DIRECTORY_PERMISSIONS",
				Value:   dir,
				Message: fmt.Sprintf("cannot create directory: %v", err),
			})
			continue
		}

		// Test write permissions
		testFile := fmt.Sprintf("%s/.write_test", dir)
		if err := os.WriteFile(testFile, []byte("test"), 0644); err != nil {
			v.errors = append(v.errors, ValidationError{
				Field:   "DIRECTORY_PERMISSIONS",
				Value:   dir,
				Message: fmt.Sprintf("directory not writable: %v", err),
			})
		} else {
			// Clean up test file
			os.Remove(testFile)
		}
	}

	if len(v.errors) > 0 {
		return v.errors
	}

	return nil
}
