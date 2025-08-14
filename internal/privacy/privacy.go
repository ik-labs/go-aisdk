package privacy

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

// PrivacyManager handles privacy protection and data handling
type PrivacyManager struct {
	mu                sync.RWMutex
	config            *PrivacyConfig
	piiDetectors      []*PIIDetector
	encryptionKey     []byte
	retentionPolicies map[DataType]*RetentionPolicy
	auditLogger       AuditLogger
	cleanupTicker     *time.Ticker
	stopCleanup       chan struct{}
}

// PrivacyConfig holds privacy protection configuration
type PrivacyConfig struct {
	EnablePIIDetection   bool                        `yaml:"enable_pii_detection" json:"enable_pii_detection"`
	EnableEncryption     bool                        `yaml:"enable_encryption" json:"enable_encryption"`
	EncryptionKey        string                      `yaml:"encryption_key" json:"encryption_key"`
	LogPromptBodies      bool                        `yaml:"log_prompt_bodies" json:"log_prompt_bodies"`
	HashOnlyMode         bool                        `yaml:"hash_only_mode" json:"hash_only_mode"`
	RetentionPolicies    map[string]*RetentionPolicy `yaml:"retention_policies" json:"retention_policies"`
	PIIDetectionRules    []*PIIDetectionRule         `yaml:"pii_detection_rules" json:"pii_detection_rules"`
	AuditLogPath         string                      `yaml:"audit_log_path" json:"audit_log_path"`
	CleanupInterval      time.Duration               `yaml:"cleanup_interval" json:"cleanup_interval"`
	SecureDeletionPasses int                         `yaml:"secure_deletion_passes" json:"secure_deletion_passes"`
}

// DataType represents different types of data for retention policies
type DataType string

const (
	DataTypePrompts    DataType = "prompts"
	DataTypeResponses  DataType = "responses"
	DataTypeLogs       DataType = "logs"
	DataTypeCache      DataType = "cache"
	DataTypeAuditTrail DataType = "audit_trail"
	DataTypeMetrics    DataType = "metrics"
	DataTypeUserData   DataType = "user_data"
)

// RetentionPolicy defines how long data should be retained
type RetentionPolicy struct {
	DataType        DataType      `yaml:"data_type" json:"data_type"`
	RetentionPeriod time.Duration `yaml:"retention_period" json:"retention_period"`
	AutoDelete      bool          `yaml:"auto_delete" json:"auto_delete"`
	EncryptAtRest   bool          `yaml:"encrypt_at_rest" json:"encrypt_at_rest"`
	SecureDelete    bool          `yaml:"secure_delete" json:"secure_delete"`
	BackupRetention time.Duration `yaml:"backup_retention" json:"backup_retention"`
}

// PIIDetectionRule defines a rule for detecting PII
type PIIDetectionRule struct {
	Name        string    `yaml:"name" json:"name"`
	Pattern     string    `yaml:"pattern" json:"pattern"`
	PIIType     PIIType   `yaml:"pii_type" json:"pii_type"`
	Confidence  float64   `yaml:"confidence" json:"confidence"`
	Action      PIIAction `yaml:"action" json:"action"`
	Replacement string    `yaml:"replacement" json:"replacement"`
	Enabled     bool      `yaml:"enabled" json:"enabled"`
}

// PIIType represents different types of PII
type PIIType string

const (
	PIITypeEmail       PIIType = "email"
	PIITypePhone       PIIType = "phone"
	PIITypeSSN         PIIType = "ssn"
	PIITypeCreditCard  PIIType = "credit_card"
	PIITypeAPIKey      PIIType = "api_key"
	PIITypeBearerToken PIIType = "bearer_token"
	PIITypeIPAddress   PIIType = "ip_address"
	PIITypeCustom      PIIType = "custom"
)

// PIIAction defines what to do when PII is detected
type PIIAction string

const (
	PIIActionRedact  PIIAction = "redact"
	PIIActionHash    PIIAction = "hash"
	PIIActionEncrypt PIIAction = "encrypt"
	PIIActionBlock   PIIAction = "block"
	PIIActionLog     PIIAction = "log"
)

// PIIDetector handles detection of specific PII types
type PIIDetector struct {
	Rule    *PIIDetectionRule
	Pattern *regexp.Regexp
}

// PIIDetectionResult represents the result of PII detection
type PIIDetectionResult struct {
	Found         bool          `json:"found"`
	PIIType       PIIType       `json:"pii_type"`
	Confidence    float64       `json:"confidence"`
	Locations     []PIILocation `json:"locations"`
	Action        PIIAction     `json:"action"`
	ProcessedText string        `json:"processed_text"`
}

// PIILocation represents where PII was found in text
type PIILocation struct {
	Start      int     `json:"start"`
	End        int     `json:"end"`
	Text       string  `json:"text"`
	PIIType    PIIType `json:"pii_type"`
	Confidence float64 `json:"confidence"`
}

// AuditLogger defines the interface for audit logging
type AuditLogger interface {
	LogDataAccess(ctx context.Context, event *DataAccessEvent) error
	LogDataRetention(ctx context.Context, event *DataRetentionEvent) error
	LogPIIDetection(ctx context.Context, event *PIIDetectionEvent) error
	LogDataDeletion(ctx context.Context, event *DataDeletionEvent) error
}

// DataAccessEvent represents a data access audit event
type DataAccessEvent struct {
	Timestamp time.Time `json:"timestamp"`
	RequestID string    `json:"request_id"`
	TenantID  string    `json:"tenant_id"`
	UserID    string    `json:"user_id"`
	DataType  DataType  `json:"data_type"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource"`
	IPAddress string    `json:"ip_address"`
	UserAgent string    `json:"user_agent"`
	Success   bool      `json:"success"`
	Reason    string    `json:"reason,omitempty"`
}

// DataRetentionEvent represents a data retention audit event
type DataRetentionEvent struct {
	Timestamp     time.Time `json:"timestamp"`
	DataType      DataType  `json:"data_type"`
	Action        string    `json:"action"`
	RecordsCount  int       `json:"records_count"`
	RetentionDays int       `json:"retention_days"`
	Success       bool      `json:"success"`
	Error         string    `json:"error,omitempty"`
}

// PIIDetectionEvent represents a PII detection audit event
type PIIDetectionEvent struct {
	Timestamp  time.Time `json:"timestamp"`
	RequestID  string    `json:"request_id"`
	TenantID   string    `json:"tenant_id"`
	PIIType    PIIType   `json:"pii_type"`
	Action     PIIAction `json:"action"`
	Confidence float64   `json:"confidence"`
	Location   string    `json:"location"`
	Success    bool      `json:"success"`
}

// DataDeletionEvent represents a data deletion audit event
type DataDeletionEvent struct {
	Timestamp    time.Time `json:"timestamp"`
	DataType     DataType  `json:"data_type"`
	ResourceID   string    `json:"resource_id"`
	SecureDelete bool      `json:"secure_delete"`
	Passes       int       `json:"passes"`
	Success      bool      `json:"success"`
	Error        string    `json:"error,omitempty"`
}

// EncryptedData represents encrypted data with metadata
type EncryptedData struct {
	Data      string    `json:"data"`
	Algorithm string    `json:"algorithm"`
	KeyID     string    `json:"key_id"`
	IV        string    `json:"iv"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

// DefaultPrivacyConfig returns default privacy configuration
func DefaultPrivacyConfig() *PrivacyConfig {
	return &PrivacyConfig{
		EnablePIIDetection:   true,
		EnableEncryption:     true,
		LogPromptBodies:      false, // Hash + metadata only by default
		HashOnlyMode:         true,
		CleanupInterval:      24 * time.Hour,
		SecureDeletionPasses: 3,
		RetentionPolicies: map[string]*RetentionPolicy{
			string(DataTypePrompts): {
				DataType:        DataTypePrompts,
				RetentionPeriod: 30 * 24 * time.Hour, // 30 days
				AutoDelete:      true,
				EncryptAtRest:   true,
				SecureDelete:    true,
				BackupRetention: 7 * 24 * time.Hour, // 7 days
			},
			string(DataTypeResponses): {
				DataType:        DataTypeResponses,
				RetentionPeriod: 30 * 24 * time.Hour, // 30 days
				AutoDelete:      true,
				EncryptAtRest:   true,
				SecureDelete:    true,
				BackupRetention: 7 * 24 * time.Hour, // 7 days
			},
			string(DataTypeLogs): {
				DataType:        DataTypeLogs,
				RetentionPeriod: 90 * 24 * time.Hour, // 90 days
				AutoDelete:      true,
				EncryptAtRest:   false,
				SecureDelete:    false,
				BackupRetention: 30 * 24 * time.Hour, // 30 days
			},
			string(DataTypeCache): {
				DataType:        DataTypeCache,
				RetentionPeriod: 7 * 24 * time.Hour, // 7 days
				AutoDelete:      true,
				EncryptAtRest:   true,
				SecureDelete:    true,
				BackupRetention: 24 * time.Hour, // 1 day
			},
			string(DataTypeAuditTrail): {
				DataType:        DataTypeAuditTrail,
				RetentionPeriod: 365 * 24 * time.Hour, // 1 year
				AutoDelete:      false,                // Keep audit trails longer
				EncryptAtRest:   true,
				SecureDelete:    true,
				BackupRetention: 90 * 24 * time.Hour, // 90 days
			},
		},
		PIIDetectionRules: []*PIIDetectionRule{
			{
				Name:        "Email Address",
				Pattern:     `[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`,
				PIIType:     PIITypeEmail,
				Confidence:  0.9,
				Action:      PIIActionRedact,
				Replacement: "[EMAIL_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "Phone Number",
				Pattern:     `\b\d{3}[-.]?\d{3}[-.]?\d{4}\b|\b\(\d{3}\)\s*\d{3}[-.]?\d{4}\b`,
				PIIType:     PIITypePhone,
				Confidence:  0.8,
				Action:      PIIActionRedact,
				Replacement: "[PHONE_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "SSN",
				Pattern:     `\b\d{3}-\d{2}-\d{4}\b`,
				PIIType:     PIITypeSSN,
				Confidence:  0.95,
				Action:      PIIActionRedact,
				Replacement: "[SSN_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "Credit Card",
				Pattern:     `\b\d{4}[-\s]?\d{4}[-\s]?\d{4}[-\s]?\d{4}\b`,
				PIIType:     PIITypeCreditCard,
				Confidence:  0.9,
				Action:      PIIActionRedact,
				Replacement: "[CARD_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "API Key",
				Pattern:     `\bsk-[A-Za-z0-9]{16,}`,
				PIIType:     PIITypeAPIKey,
				Confidence:  0.95,
				Action:      PIIActionRedact,
				Replacement: "[API_KEY_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "Bearer Token",
				Pattern:     `Bearer\s+[A-Za-z0-9\-._~+/]+=*`,
				PIIType:     PIITypeBearerToken,
				Confidence:  0.95,
				Action:      PIIActionRedact,
				Replacement: "Bearer [TOKEN_REDACTED]",
				Enabled:     true,
			},
			{
				Name:        "IP Address",
				Pattern:     `\b(?:\d{1,3}\.){3}\d{1,3}\b`,
				PIIType:     PIITypeIPAddress,
				Confidence:  0.7,
				Action:      PIIActionHash,
				Replacement: "[IP_HASHED]",
				Enabled:     false, // Disabled by default as IPs might be needed for debugging
			},
		},
		AuditLogPath: "./logs/privacy_audit.log",
	}
}

// NewPrivacyManager creates a new privacy manager
func NewPrivacyManager(config *PrivacyConfig, auditLogger AuditLogger) (*PrivacyManager, error) {
	if config == nil {
		config = DefaultPrivacyConfig()
	}

	pm := &PrivacyManager{
		config:            config,
		retentionPolicies: make(map[DataType]*RetentionPolicy),
		auditLogger:       auditLogger,
		stopCleanup:       make(chan struct{}),
	}

	// Load encryption key
	if config.EnableEncryption {
		if err := pm.loadEncryptionKey(config.EncryptionKey); err != nil {
			return nil, fmt.Errorf("failed to load encryption key: %w", err)
		}
	}

	// Compile PII detection rules
	if config.EnablePIIDetection {
		if err := pm.compilePIIDetectors(config.PIIDetectionRules); err != nil {
			return nil, fmt.Errorf("failed to compile PII detectors: %w", err)
		}
	}

	// Load retention policies
	for dataTypeStr, policy := range config.RetentionPolicies {
		dataType := DataType(dataTypeStr)
		pm.retentionPolicies[dataType] = policy
	}

	// Start cleanup routine if auto-cleanup is enabled
	if config.CleanupInterval > 0 {
		pm.startCleanupRoutine()
	}

	return pm, nil
}

// loadEncryptionKey loads the encryption key for data encryption
func (pm *PrivacyManager) loadEncryptionKey(configKey string) error {
	var keyStr string

	// Try environment variable first
	if envKey := os.Getenv("PRIVACY_ENCRYPTION_KEY"); envKey != "" {
		keyStr = envKey
	} else if configKey != "" {
		keyStr = configKey
	} else {
		// Generate a new key for development
		key := make([]byte, 32) // AES-256
		if _, err := rand.Read(key); err != nil {
			return fmt.Errorf("failed to generate encryption key: %w", err)
		}
		keyStr = base64.StdEncoding.EncodeToString(key)

		fmt.Fprintf(os.Stderr, "WARNING: Using generated privacy encryption key. Set PRIVACY_ENCRYPTION_KEY environment variable for production.\n")
	}

	// Decode base64 key
	key, err := base64.StdEncoding.DecodeString(keyStr)
	if err != nil {
		return fmt.Errorf("invalid encryption key format: %w", err)
	}

	if len(key) != 32 {
		return fmt.Errorf("encryption key must be 32 bytes (256 bits), got %d bytes", len(key))
	}

	pm.encryptionKey = key
	return nil
}

// compilePIIDetectors compiles PII detection rules into detectors
func (pm *PrivacyManager) compilePIIDetectors(rules []*PIIDetectionRule) error {
	pm.piiDetectors = make([]*PIIDetector, 0, len(rules))

	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}

		pattern, err := regexp.Compile(rule.Pattern)
		if err != nil {
			return fmt.Errorf("invalid PII detection pattern for %s: %w", rule.Name, err)
		}

		detector := &PIIDetector{
			Rule:    rule,
			Pattern: pattern,
		}

		pm.piiDetectors = append(pm.piiDetectors, detector)
	}

	return nil
}

// ProcessPromptData processes prompt data according to privacy policies
func (pm *PrivacyManager) ProcessPromptData(ctx context.Context, req *types.ChatRequest, tenantID string) (*ProcessedData, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	processed := &ProcessedData{
		RequestID: req.Metadata.RequestID,
		TenantID:  tenantID,
		Timestamp: time.Now(),
	}

	// Extract prompt text
	var promptText strings.Builder
	for _, msg := range req.Messages {
		for _, content := range msg.Content {
			if str, ok := content.Data.(string); ok {
				promptText.WriteString(str)
				promptText.WriteString(" ")
			}
		}
	}

	originalText := promptText.String()
	processed.OriginalSize = len(originalText)

	// Create hash for audit trail
	processed.ContentHash = pm.hashContent(originalText)

	// Detect PII if enabled
	if pm.config.EnablePIIDetection {
		piiResult, err := pm.detectPII(originalText)
		if err != nil {
			return nil, fmt.Errorf("PII detection failed: %w", err)
		}
		processed.PIIDetected = piiResult.Found
		processed.PIITypes = make([]PIIType, len(piiResult.Locations))
		for i, loc := range piiResult.Locations {
			processed.PIITypes[i] = loc.PIIType
		}
		processed.ProcessedText = piiResult.ProcessedText

		// Log PII detection event
		if piiResult.Found && pm.auditLogger != nil {
			for _, loc := range piiResult.Locations {
				event := &PIIDetectionEvent{
					Timestamp:  time.Now(),
					RequestID:  req.Metadata.RequestID,
					TenantID:   tenantID,
					PIIType:    loc.PIIType,
					Action:     piiResult.Action,
					Confidence: loc.Confidence,
					Location:   "prompt",
					Success:    true,
				}
				pm.auditLogger.LogPIIDetection(ctx, event)
			}
		}
	} else {
		processed.ProcessedText = originalText
	}

	// Handle prompt body logging
	if pm.config.LogPromptBodies {
		processed.LoggableContent = processed.ProcessedText
	} else if pm.config.HashOnlyMode {
		processed.LoggableContent = fmt.Sprintf("hash:%s size:%d", processed.ContentHash, processed.OriginalSize)
	} else {
		processed.LoggableContent = ""
	}

	// Encrypt if required
	if pm.config.EnableEncryption {
		encrypted, err := pm.encryptData(processed.ProcessedText)
		if err != nil {
			return nil, fmt.Errorf("encryption failed: %w", err)
		}
		processed.EncryptedContent = encrypted
	}

	// Log data access event
	if pm.auditLogger != nil {
		event := &DataAccessEvent{
			Timestamp: time.Now(),
			RequestID: req.Metadata.RequestID,
			TenantID:  tenantID,
			DataType:  DataTypePrompts,
			Action:    "process",
			Resource:  "chat_request",
			Success:   true,
		}
		pm.auditLogger.LogDataAccess(ctx, event)
	}

	return processed, nil
}

// ProcessResponseData processes response data according to privacy policies
func (pm *PrivacyManager) ProcessResponseData(ctx context.Context, resp *types.ChatResponse) (*ProcessedData, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	processed := &ProcessedData{
		RequestID: resp.Metadata.RequestID,
		TenantID:  resp.Metadata.TenantID,
		Timestamp: time.Now(),
	}

	// Extract response text
	var responseText strings.Builder
	for _, msg := range resp.Messages {
		for _, content := range msg.Content {
			if str, ok := content.Data.(string); ok {
				responseText.WriteString(str)
				responseText.WriteString(" ")
			}
		}
	}

	originalText := responseText.String()
	processed.OriginalSize = len(originalText)
	processed.ContentHash = pm.hashContent(originalText)

	// Detect PII in response if enabled
	if pm.config.EnablePIIDetection {
		piiResult, err := pm.detectPII(originalText)
		if err != nil {
			return nil, fmt.Errorf("PII detection failed: %w", err)
		}
		processed.PIIDetected = piiResult.Found
		processed.PIITypes = make([]PIIType, len(piiResult.Locations))
		for i, loc := range piiResult.Locations {
			processed.PIITypes[i] = loc.PIIType
		}
		processed.ProcessedText = piiResult.ProcessedText

		// Log PII detection in response
		if piiResult.Found && pm.auditLogger != nil {
			for _, loc := range piiResult.Locations {
				event := &PIIDetectionEvent{
					Timestamp:  time.Now(),
					RequestID:  resp.Metadata.RequestID,
					TenantID:   resp.Metadata.TenantID,
					PIIType:    loc.PIIType,
					Action:     piiResult.Action,
					Confidence: loc.Confidence,
					Location:   "response",
					Success:    true,
				}
				pm.auditLogger.LogPIIDetection(ctx, event)
			}
		}
	} else {
		processed.ProcessedText = originalText
	}

	// Encrypt if required
	if pm.config.EnableEncryption {
		encrypted, err := pm.encryptData(processed.ProcessedText)
		if err != nil {
			return nil, fmt.Errorf("encryption failed: %w", err)
		}
		processed.EncryptedContent = encrypted
	}

	return processed, nil
}

// detectPII detects PII in text using compiled detectors
func (pm *PrivacyManager) detectPII(text string) (*PIIDetectionResult, error) {
	result := &PIIDetectionResult{
		Found:         false,
		Locations:     make([]PIILocation, 0),
		ProcessedText: text,
	}

	for _, detector := range pm.piiDetectors {
		matches := detector.Pattern.FindAllStringSubmatchIndex(text, -1)

		for _, match := range matches {
			if len(match) >= 2 {
				start, end := match[0], match[1]
				matchedText := text[start:end]

				location := PIILocation{
					Start:      start,
					End:        end,
					Text:       matchedText,
					PIIType:    detector.Rule.PIIType,
					Confidence: detector.Rule.Confidence,
				}

				result.Locations = append(result.Locations, location)
				result.Found = true
				result.PIIType = detector.Rule.PIIType
				result.Action = detector.Rule.Action

				// Apply the action
				switch detector.Rule.Action {
				case PIIActionRedact:
					result.ProcessedText = strings.Replace(result.ProcessedText, matchedText, detector.Rule.Replacement, 1)
				case PIIActionHash:
					hash := pm.hashContent(matchedText)
					replacement := fmt.Sprintf("%s_%s", detector.Rule.Replacement, hash[:8])
					result.ProcessedText = strings.Replace(result.ProcessedText, matchedText, replacement, 1)
				case PIIActionEncrypt:
					if pm.config.EnableEncryption {
						encrypted, err := pm.encryptData(matchedText)
						if err == nil {
							replacement := fmt.Sprintf("[ENCRYPTED_%s]", encrypted.KeyID)
							result.ProcessedText = strings.Replace(result.ProcessedText, matchedText, replacement, 1)
						}
					}
				case PIIActionBlock:
					return nil, fmt.Errorf("blocked due to PII detection: %s", detector.Rule.PIIType)
				}
			}
		}
	}

	return result, nil
}

// encryptData encrypts data using AES-GCM
func (pm *PrivacyManager) encryptData(plaintext string) (*EncryptedData, error) {
	if len(pm.encryptionKey) == 0 {
		return nil, fmt.Errorf("no encryption key available")
	}

	block, err := aes.NewCipher(pm.encryptionKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// Generate key ID for tracking
	keyHash := sha256.Sum256(pm.encryptionKey)
	keyID := hex.EncodeToString(keyHash[:4]) // First 4 bytes as hex

	encrypted := &EncryptedData{
		Data:      base64.StdEncoding.EncodeToString(ciphertext),
		Algorithm: "AES-256-GCM",
		KeyID:     keyID,
		IV:        base64.StdEncoding.EncodeToString(nonce),
		CreatedAt: time.Now(),
	}

	return encrypted, nil
}

// decryptData decrypts data using AES-GCM
func (pm *PrivacyManager) decryptData(encrypted *EncryptedData) (string, error) {
	if len(pm.encryptionKey) == 0 {
		return "", fmt.Errorf("no encryption key available")
	}

	data, err := base64.StdEncoding.DecodeString(encrypted.Data)
	if err != nil {
		return "", fmt.Errorf("failed to decode encrypted data: %w", err)
	}

	block, err := aes.NewCipher(pm.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("encrypted data too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// hashContent creates a SHA256 hash of content
func (pm *PrivacyManager) hashContent(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])[:16] // First 16 chars for brevity
}

// startCleanupRoutine starts the automatic cleanup routine
func (pm *PrivacyManager) startCleanupRoutine() {
	pm.cleanupTicker = time.NewTicker(pm.config.CleanupInterval)

	go func() {
		for {
			select {
			case <-pm.cleanupTicker.C:
				pm.performCleanup()
			case <-pm.stopCleanup:
				return
			}
		}
	}()
}

// performCleanup performs automatic data cleanup based on retention policies
func (pm *PrivacyManager) performCleanup() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	for dataType, policy := range pm.retentionPolicies {
		if !policy.AutoDelete {
			continue
		}

		cutoffTime := time.Now().Add(-policy.RetentionPeriod)

		// This is a placeholder - actual implementation would depend on storage backend
		count, err := pm.cleanupDataType(dataType, cutoffTime, policy.SecureDelete)

		// Log retention event
		if pm.auditLogger != nil {
			event := &DataRetentionEvent{
				Timestamp:     time.Now(),
				DataType:      dataType,
				Action:        "cleanup",
				RecordsCount:  count,
				RetentionDays: int(policy.RetentionPeriod.Hours() / 24),
				Success:       err == nil,
			}
			if err != nil {
				event.Error = err.Error()
			}
			pm.auditLogger.LogDataRetention(context.Background(), event)
		}
	}
}

// cleanupDataType cleans up data of a specific type (placeholder implementation)
func (pm *PrivacyManager) cleanupDataType(_ DataType, _ time.Time, _ bool) (int, error) {
	// This is a placeholder implementation
	// Real implementation would interact with storage backends (database, file system, etc.)

	// For demonstration, we'll just return a count
	// In practice, this would:
	// 1. Query storage for records older than cutoffTime
	// 2. If secureDelete is true, perform secure deletion (multiple overwrites)
	// 3. Remove records from storage
	// 4. Return count of deleted records

	return 0, nil
}

// SecureDelete performs secure deletion of a file
func (pm *PrivacyManager) SecureDelete(filePath string) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	fileSize := info.Size()

	// Open file for writing
	file, err := os.OpenFile(filePath, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("failed to open file for secure deletion: %w", err)
	}
	defer file.Close()

	// Perform multiple overwrite passes
	for pass := 0; pass < pm.config.SecureDeletionPasses; pass++ {
		// Seek to beginning
		if _, err := file.Seek(0, 0); err != nil {
			return fmt.Errorf("failed to seek to beginning: %w", err)
		}

		// Generate random data for this pass
		randomData := make([]byte, 4096) // 4KB chunks

		for written := int64(0); written < fileSize; {
			chunkSize := int64(len(randomData))
			if written+chunkSize > fileSize {
				chunkSize = fileSize - written
				randomData = randomData[:chunkSize]
			}

			if _, err := rand.Read(randomData); err != nil {
				return fmt.Errorf("failed to generate random data: %w", err)
			}

			if _, err := file.Write(randomData); err != nil {
				return fmt.Errorf("failed to write random data: %w", err)
			}

			written += chunkSize
		}

		// Sync to ensure data is written to disk
		if err := file.Sync(); err != nil {
			return fmt.Errorf("failed to sync file: %w", err)
		}
	}

	// Close file before deletion
	file.Close()

	// Finally, delete the file
	if err := os.Remove(filePath); err != nil {
		return fmt.Errorf("failed to remove file: %w", err)
	}

	// Log deletion event
	if pm.auditLogger != nil {
		event := &DataDeletionEvent{
			Timestamp:    time.Now(),
			DataType:     DataTypeUserData, // Generic type for files
			ResourceID:   filePath,
			SecureDelete: true,
			Passes:       pm.config.SecureDeletionPasses,
			Success:      true,
		}
		pm.auditLogger.LogDataDeletion(context.Background(), event)
	}

	return nil
}

// GetRetentionPolicy returns the retention policy for a data type
func (pm *PrivacyManager) GetRetentionPolicy(dataType DataType) *RetentionPolicy {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	return pm.retentionPolicies[dataType]
}

// UpdateRetentionPolicy updates the retention policy for a data type
func (pm *PrivacyManager) UpdateRetentionPolicy(dataType DataType, policy *RetentionPolicy) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	pm.retentionPolicies[dataType] = policy
}

// Close shuts down the privacy manager
func (pm *PrivacyManager) Close() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	// Stop cleanup routine
	if pm.cleanupTicker != nil {
		pm.cleanupTicker.Stop()
		close(pm.stopCleanup)
	}

	// Clear encryption key from memory
	if pm.encryptionKey != nil {
		for i := range pm.encryptionKey {
			pm.encryptionKey[i] = 0
		}
		pm.encryptionKey = nil
	}

	return nil
}

// ProcessedData represents data that has been processed for privacy
type ProcessedData struct {
	RequestID        string         `json:"request_id"`
	TenantID         string         `json:"tenant_id"`
	Timestamp        time.Time      `json:"timestamp"`
	OriginalSize     int            `json:"original_size"`
	ContentHash      string         `json:"content_hash"`
	ProcessedText    string         `json:"processed_text"`
	LoggableContent  string         `json:"loggable_content"`
	EncryptedContent *EncryptedData `json:"encrypted_content,omitempty"`
	PIIDetected      bool           `json:"pii_detected"`
	PIITypes         []PIIType      `json:"pii_types,omitempty"`
}
