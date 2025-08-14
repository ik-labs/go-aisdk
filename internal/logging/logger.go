package logging

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/example/go-ai-sdk/internal/config"
	"github.com/example/go-ai-sdk/internal/privacy"
	"github.com/example/go-ai-sdk/internal/types"
)

// Logger provides structured logging with PII redaction
type Logger struct {
	slog           *slog.Logger
	redactPII      bool
	logPrompts     bool
	piiPatterns    []*regexp.Regexp
	privacyManager *privacy.PrivacyManager
	secretManager  *config.SecretManager
}

// Config holds logger configuration
type Config struct {
	Level      slog.Level `yaml:"level" json:"level"`
	RedactPII  bool       `yaml:"redact_pii" json:"redact_pii"`
	LogPrompts bool       `yaml:"log_prompts" json:"log_prompts"`
}

// DefaultConfig returns default logger configuration
func DefaultConfig() *Config {
	return &Config{
		Level:      slog.LevelInfo,
		RedactPII:  true,
		LogPrompts: false, // Hash + metadata only by default
	}
}

// NewLogger creates a new structured logger
func NewLogger(config *Config, handler slog.Handler) *Logger {
	if config == nil {
		config = DefaultConfig()
	}

	logger := &Logger{
		slog:       slog.New(handler),
		redactPII:  config.RedactPII,
		logPrompts: config.LogPrompts,
	}

	// Compile PII patterns
	logger.compilePIIPatterns()

	return logger
}

// NewLoggerWithPrivacy creates a new structured logger with privacy manager integration
func NewLoggerWithPrivacy(config *Config, handler slog.Handler, privacyManager *privacy.PrivacyManager) *Logger {
	logger := NewLogger(config, handler)
	logger.privacyManager = privacyManager
	return logger
}

// NewLoggerWithSecrets creates a new structured logger with secret manager integration
func NewLoggerWithSecrets(config *Config, handler slog.Handler, secretManager *config.SecretManager) *Logger {
	logger := NewLogger(config, handler)
	logger.secretManager = secretManager
	return logger
}

// NewLoggerWithPrivacyAndSecrets creates a new structured logger with both privacy and secret manager integration
func NewLoggerWithPrivacyAndSecrets(config *Config, handler slog.Handler, privacyManager *privacy.PrivacyManager, secretManager *config.SecretManager) *Logger {
	logger := NewLogger(config, handler)
	logger.privacyManager = privacyManager
	logger.secretManager = secretManager
	return logger
}

// compilePIIPatterns compiles regex patterns for PII detection
func (l *Logger) compilePIIPatterns() {
	patterns := []string{
		// Bearer tokens
		`Bearer\s+[A-Za-z0-9\-._~+/]+=*`,
		// Email addresses
		`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`,
		// Phone numbers (basic patterns)
		`\b\d{3}[-.]?\d{3}[-.]?\d{4}\b`,
		`\b\(\d{3}\)\s*\d{3}[-.]?\d{4}\b`,
		// Credit card numbers (basic pattern)
		`\b\d{4}[-\s]?\d{4}[-\s]?\d{4}[-\s]?\d{4}\b`,
		// SSN pattern
		`\b\d{3}-\d{2}-\d{4}\b`,
		// API keys (sk- prefix pattern)
		`\bsk-[A-Za-z0-9]{16,}`,
		// API keys (common patterns with key/value)
		`(?i)(api[_-]?key|secret|token|password)\s*[:=]\s*(['""]?[A-Za-z0-9\-._~+/]{16,}['""]?)`,
	}

	l.piiPatterns = make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		if compiled, err := regexp.Compile(pattern); err == nil {
			l.piiPatterns = append(l.piiPatterns, compiled)
		}
	}
}

// redactText removes PII from text if redaction is enabled
func (l *Logger) redactText(text string) string {
	if !l.redactPII {
		return text
	}

	// Use secret manager if available for more sophisticated redaction
	if l.secretManager != nil {
		return l.secretManager.RedactSecrets(text)
	}

	// Fallback to pattern-based redaction
	result := text
	for i, pattern := range l.piiPatterns {
		if i == len(l.piiPatterns)-1 { // Last pattern (key=value) with capture groups
			result = pattern.ReplaceAllString(result, "${1}=[REDACTED]")
		} else {
			result = pattern.ReplaceAllString(result, "[REDACTED]")
		}
	}
	return result
}

// hashContent creates a SHA256 hash of content for audit trails
func (l *Logger) hashContent(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])[:16] // First 16 chars for brevity
}

// LogRequest logs an incoming request with correlation ID
func (l *Logger) LogRequest(ctx context.Context, req *types.ChatRequest, tenantID string) {
	fields := []interface{}{
		"request_id", req.Metadata.RequestID,
		"tenant_id", tenantID,
		"model", req.Model,
		"messages", len(req.Messages),
		"tools", len(req.Tools),
		"stream", req.Stream,
		"json_mode", req.JSONMode,
		"max_tokens", req.MaxTokens,
		"temperature", req.Temperature,
	}

	// Process prompt data through privacy manager if available
	if len(req.Messages) > 0 {
		if l.privacyManager != nil {
			// Use privacy manager for comprehensive processing
			processed, err := l.privacyManager.ProcessPromptData(ctx, req, tenantID)
			if err != nil {
				l.slog.ErrorContext(ctx, "Failed to process prompt data for privacy", "error", err)
				// Fallback to basic hash
				var promptBuilder strings.Builder
				for _, msg := range req.Messages {
					for _, content := range msg.Content {
						if str, ok := content.Data.(string); ok {
							promptBuilder.WriteString(str)
						}
					}
				}
				promptHash := l.hashContent(promptBuilder.String())
				fields = append(fields, "prompt_hash", promptHash)
			} else {
				fields = append(fields, "prompt_hash", processed.ContentHash)
				fields = append(fields, "prompt_size", processed.OriginalSize)

				if processed.PIIDetected {
					fields = append(fields, "pii_detected", true)
					fields = append(fields, "pii_types", processed.PIITypes)
				}

				// Add loggable content based on privacy settings
				if processed.LoggableContent != "" {
					fields = append(fields, "prompt_content", processed.LoggableContent)
				}
			}
		} else {
			// Fallback to basic processing
			var promptBuilder strings.Builder
			for _, msg := range req.Messages {
				for _, content := range msg.Content {
					if str, ok := content.Data.(string); ok {
						promptBuilder.WriteString(str)
					}
				}
			}
			promptHash := l.hashContent(promptBuilder.String())
			fields = append(fields, "prompt_hash", promptHash)

			// Log actual prompts only if enabled
			if l.logPrompts {
				redactedPrompt := l.redactText(promptBuilder.String())
				fields = append(fields, "prompt_content", redactedPrompt)
			}
		}
	}

	// Add user metadata if available
	if req.Metadata.UserID != "" {
		fields = append(fields, "user_id", req.Metadata.UserID)
	}
	if req.Metadata.IdempotencyKey != "" {
		fields = append(fields, "idempotency_key", req.Metadata.IdempotencyKey)
	}
	if len(req.Metadata.Tags) > 0 {
		fields = append(fields, "tags", req.Metadata.Tags)
	}

	l.slog.InfoContext(ctx, "Processing request", fields...)
}

// LogResponse logs a successful response
func (l *Logger) LogResponse(ctx context.Context, resp *types.ChatResponse, duration time.Duration) {
	fields := []interface{}{
		"request_id", resp.Metadata.RequestID,
		"route_id", resp.Metadata.RouteID,
		"provider", resp.Metadata.Provider,
		"model", resp.Metadata.Model,
		"processing_time_ms", duration.Milliseconds(),
		"prompt_tokens", resp.Usage.PromptTokens,
		"completion_tokens", resp.Usage.CompletionTokens,
		"total_tokens", resp.Usage.TotalTokens,
		"cost_usd", resp.Cost.USD,
		"cost_estimated", resp.Cost.Estimated,
		"cached", resp.Metadata.Cached,
	}

	if resp.Metadata.FirstTokenTime > 0 {
		fields = append(fields, "first_token_time_ms", resp.Metadata.FirstTokenTime.Milliseconds())
	}

	l.slog.InfoContext(ctx, "Request completed", fields...)
}

// LogStreamStart logs the start of a streaming request
func (l *Logger) LogStreamStart(ctx context.Context, req *types.ChatRequest, tenantID string) {
	l.LogRequest(ctx, req, tenantID)
	l.slog.InfoContext(ctx, "Starting stream", "request_id", req.Metadata.RequestID)
}

// LogStreamEnd logs the completion of a streaming request
func (l *Logger) LogStreamEnd(ctx context.Context, requestID string, usage *types.Usage, cost *types.Cost, duration time.Duration) {
	fields := []interface{}{
		"request_id", requestID,
		"processing_time_ms", duration.Milliseconds(),
	}

	if usage != nil {
		fields = append(fields,
			"prompt_tokens", usage.PromptTokens,
			"completion_tokens", usage.CompletionTokens,
			"total_tokens", usage.TotalTokens,
		)
	}

	if cost != nil {
		fields = append(fields,
			"cost_usd", cost.USD,
			"cost_estimated", cost.Estimated,
		)
	}

	l.slog.InfoContext(ctx, "Stream completed", fields...)
}

// LogError logs an error with context
func (l *Logger) LogError(ctx context.Context, err error, requestID string, fields ...interface{}) {
	logFields := []interface{}{
		"request_id", requestID,
		"error", l.redactText(err.Error()),
	}
	logFields = append(logFields, fields...)

	// Add structured error information if it's an APIError
	if apiErr, ok := err.(*types.APIError); ok {
		logFields = append(logFields,
			"error_code", string(apiErr.Code),
			"temporary", apiErr.Temporary,
		)
		if apiErr.Data.Provider != "" {
			logFields = append(logFields, "provider", apiErr.Data.Provider)
		}
		if apiErr.Data.Model != "" {
			logFields = append(logFields, "model", apiErr.Data.Model)
		}
		if apiErr.Data.RetryAfterMS > 0 {
			logFields = append(logFields, "retry_after_ms", apiErr.Data.RetryAfterMS)
		}
	}

	l.slog.ErrorContext(ctx, "Request failed", logFields...)
}

// LogRouteDecision logs routing decisions for observability
func (l *Logger) LogRouteDecision(ctx context.Context, requestID, provider, model, reason string) {
	l.slog.InfoContext(ctx, "Route decision",
		"request_id", requestID,
		"provider", provider,
		"model", model,
		"reason", reason,
	)
}

// LogCapabilityDowngrade logs capability downgrades
func (l *Logger) LogCapabilityDowngrade(ctx context.Context, requestID, capability, reason string) {
	l.slog.WarnContext(ctx, "Capability downgrade",
		"request_id", requestID,
		"capability", capability,
		"reason", reason,
	)
}

// LogPolicyViolation logs policy violations
func (l *Logger) LogPolicyViolation(ctx context.Context, requestID, policy, reason string, details map[string]interface{}) {
	fields := []interface{}{
		"request_id", requestID,
		"policy", policy,
		"reason", reason,
	}

	for k, v := range details {
		fields = append(fields, k, v)
	}

	l.slog.WarnContext(ctx, "Policy violation", fields...)
}

// LogAuth logs authentication events
func (l *Logger) LogAuth(ctx context.Context, event, tenantID, userID string, success bool, details ...interface{}) {
	fields := []interface{}{
		"event", event,
		"tenant_id", tenantID,
		"user_id", userID,
		"success", success,
	}
	fields = append(fields, details...)

	if success {
		l.slog.InfoContext(ctx, "Authentication event", fields...)
	} else {
		l.slog.WarnContext(ctx, "Authentication failed", fields...)
	}
}

// LogRateLimit logs rate limiting events
func (l *Logger) LogRateLimit(ctx context.Context, tenantID, userID string, limit, current int, retryAfter time.Duration) {
	l.slog.WarnContext(ctx, "Rate limit exceeded",
		"tenant_id", tenantID,
		"user_id", userID,
		"limit", limit,
		"current", current,
		"retry_after_ms", retryAfter.Milliseconds(),
	)
}

// LogCacheEvent logs cache hit/miss events
func (l *Logger) LogCacheEvent(ctx context.Context, requestID, event string, hit bool, details ...interface{}) {
	fields := []interface{}{
		"request_id", requestID,
		"cache_event", event,
		"cache_hit", hit,
	}
	fields = append(fields, details...)

	l.slog.InfoContext(ctx, "Cache event", fields...)
}

// LogMetrics logs periodic metrics for monitoring
func (l *Logger) LogMetrics(ctx context.Context, metrics map[string]interface{}) {
	fields := make([]interface{}, 0, len(metrics)*2)
	for k, v := range metrics {
		fields = append(fields, k, v)
	}

	l.slog.InfoContext(ctx, "Metrics snapshot", fields...)
}

// WithFields returns a logger with additional fields
func (l *Logger) WithFields(fields ...interface{}) *Logger {
	return &Logger{
		slog:           l.slog.With(fields...),
		redactPII:      l.redactPII,
		logPrompts:     l.logPrompts,
		piiPatterns:    l.piiPatterns,
		privacyManager: l.privacyManager,
		secretManager:  l.secretManager,
	}
}

// WithContext returns a logger with context
func (l *Logger) WithContext(ctx context.Context) *Logger {
	return &Logger{
		slog:           l.slog.With(),
		redactPII:      l.redactPII,
		logPrompts:     l.logPrompts,
		piiPatterns:    l.piiPatterns,
		privacyManager: l.privacyManager,
		secretManager:  l.secretManager,
	}
}

// Info logs an info message
func (l *Logger) Info(msg string, fields ...interface{}) {
	l.slog.Info(msg, fields...)
}

// Warn logs a warning message
func (l *Logger) Warn(msg string, fields ...interface{}) {
	l.slog.Warn(msg, fields...)
}

// Error logs an error message
func (l *Logger) Error(msg string, fields ...interface{}) {
	l.slog.Error(msg, fields...)
}

// Debug logs a debug message
func (l *Logger) Debug(msg string, fields ...interface{}) {
	l.slog.Debug(msg, fields...)
}
