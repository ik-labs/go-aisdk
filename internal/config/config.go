package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// SecretManager handles secure configuration loading and management
type SecretManager struct {
	mu             sync.RWMutex
	encryptionKey  []byte
	secrets        map[string]string
	tenantVaults   map[string]*TenantVault
	watchers       []ConfigWatcher
	redactionRegex []*regexp.Regexp
	hotReloadPaths []string
	lastModified   map[string]time.Time
	vaultPath      string
}

// TenantVault holds encrypted secrets for a specific tenant
type TenantVault struct {
	TenantID      string            `json:"tenant_id" yaml:"tenant_id"`
	ProviderKeys  map[string]string `json:"provider_keys" yaml:"provider_keys"`
	CustomSecrets map[string]string `json:"custom_secrets" yaml:"custom_secrets"`
	CreatedAt     time.Time         `json:"created_at" yaml:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at" yaml:"updated_at"`
	Encrypted     bool              `json:"encrypted" yaml:"encrypted"`
}

// ConfigWatcher defines the interface for configuration change notifications
type ConfigWatcher interface {
	OnConfigChange(path string, config interface{}) error
}

// SecretManagerConfig holds configuration for the secret manager
type SecretManagerConfig struct {
	EncryptionKey    string        `yaml:"encryption_key" json:"encryption_key"`
	VaultPath        string        `yaml:"vault_path" json:"vault_path"`
	HotReloadPaths   []string      `yaml:"hot_reload_paths" json:"hot_reload_paths"`
	RedactPatterns   []string      `yaml:"redact_patterns" json:"redact_patterns"`
	CheckInterval    time.Duration `yaml:"check_interval" json:"check_interval"`
	EnableEncryption bool          `yaml:"enable_encryption" json:"enable_encryption"`
}

// DefaultSecretManagerConfig returns default configuration
func DefaultSecretManagerConfig() *SecretManagerConfig {
	return &SecretManagerConfig{
		EncryptionKey:    "", // Will be loaded from environment
		VaultPath:        "./vaults",
		HotReloadPaths:   []string{"./configs/pricing.json", "./configs/routing.yaml"},
		CheckInterval:    30 * time.Second,
		EnableEncryption: true,
		RedactPatterns: []string{
			// Bearer tokens
			`Bearer\s+[A-Za-z0-9\-._~+/]+=*`,
			// API keys with sk- prefix
			`\bsk-[A-Za-z0-9]{16,}`,
			// Generic API keys
			`(?i)(api[_-]?key|secret|token|password)\s*[:=]\s*(['""]?[A-Za-z0-9\-._~+/]{16,}['""]?)`,
			// AWS keys
			`AKIA[0-9A-Z]{16}`,
			// JWT tokens
			`eyJ[A-Za-z0-9\-_]+\.eyJ[A-Za-z0-9\-_]+\.[A-Za-z0-9\-_.+/]*`,
			// Email addresses
			`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`,
			// Phone numbers
			`\b\d{3}[-.]?\d{3}[-.]?\d{4}\b`,
			// Credit card numbers
			`\b\d{4}[-\s]?\d{4}[-\s]?\d{4}[-\s]?\d{4}\b`,
			// SSN
			`\b\d{3}-\d{2}-\d{4}\b`,
		},
	}
}

// NewSecretManager creates a new secret manager
func NewSecretManager(config *SecretManagerConfig) (*SecretManager, error) {
	if config == nil {
		config = DefaultSecretManagerConfig()
	}

	sm := &SecretManager{
		secrets:        make(map[string]string),
		tenantVaults:   make(map[string]*TenantVault),
		watchers:       make([]ConfigWatcher, 0),
		hotReloadPaths: config.HotReloadPaths,
		lastModified:   make(map[string]time.Time),
		vaultPath:      config.VaultPath,
	}

	// Load encryption key
	if err := sm.loadEncryptionKey(config.EncryptionKey); err != nil {
		return nil, fmt.Errorf("failed to load encryption key: %w", err)
	}

	// Compile redaction patterns
	if err := sm.compileRedactionPatterns(config.RedactPatterns); err != nil {
		return nil, fmt.Errorf("failed to compile redaction patterns: %w", err)
	}

	// Load tenant vaults
	if err := sm.loadTenantVaults(config.VaultPath); err != nil {
		return nil, fmt.Errorf("failed to load tenant vaults: %w", err)
	}

	// Load environment variables
	sm.loadEnvironmentSecrets()

	// Start hot-reload monitoring if paths are configured
	if len(config.HotReloadPaths) > 0 && config.CheckInterval > 0 {
		go sm.startHotReloadMonitor(config.CheckInterval)
	}

	return sm, nil
}

// loadEncryptionKey loads the encryption key from environment or generates one
func (sm *SecretManager) loadEncryptionKey(configKey string) error {
	var keyStr string

	// Try environment variable first
	if envKey := os.Getenv("SECRET_ENCRYPTION_KEY"); envKey != "" {
		keyStr = envKey
	} else if configKey != "" {
		keyStr = configKey
	} else {
		// Generate a new key for development (not recommended for production)
		key := make([]byte, 32) // AES-256
		if _, err := rand.Read(key); err != nil {
			return fmt.Errorf("failed to generate encryption key: %w", err)
		}
		keyStr = base64.StdEncoding.EncodeToString(key)

		// Warn about using generated key
		fmt.Fprintf(os.Stderr, "WARNING: Using generated encryption key. Set SECRET_ENCRYPTION_KEY environment variable for production.\n")
	}

	// Decode base64 key
	key, err := base64.StdEncoding.DecodeString(keyStr)
	if err != nil {
		return fmt.Errorf("invalid encryption key format: %w", err)
	}

	if len(key) != 32 {
		return fmt.Errorf("encryption key must be 32 bytes (256 bits), got %d bytes", len(key))
	}

	sm.encryptionKey = key
	return nil
}

// compileRedactionPatterns compiles regex patterns for secret redaction
func (sm *SecretManager) compileRedactionPatterns(patterns []string) error {
	sm.redactionRegex = make([]*regexp.Regexp, 0, len(patterns))

	for _, pattern := range patterns {
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid redaction pattern %q: %w", pattern, err)
		}
		sm.redactionRegex = append(sm.redactionRegex, compiled)
	}

	return nil
}

// loadEnvironmentSecrets loads secrets from environment variables
func (sm *SecretManager) loadEnvironmentSecrets() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Common provider API keys
	providerKeys := map[string]string{
		"OPENAI_API_KEY":        "openai_api_key",
		"ANTHROPIC_API_KEY":     "anthropic_api_key",
		"COHERE_API_KEY":        "cohere_api_key",
		"AWS_ACCESS_KEY_ID":     "aws_access_key_id",
		"AWS_SECRET_ACCESS_KEY": "aws_secret_access_key",
		"OLLAMA_API_KEY":        "ollama_api_key",
	}

	// Gateway-specific secrets
	gatewayKeys := map[string]string{
		"GATEWAY_HMAC_KEY": "gateway_hmac_key",
		"GATEWAY_JWT_KEY":  "gateway_jwt_key",
		"REDIS_URL":        "redis_url",
		"DATABASE_URL":     "database_url",
	}

	// Load all environment variables
	allKeys := make(map[string]string)
	for envKey, secretKey := range providerKeys {
		allKeys[envKey] = secretKey
	}
	for envKey, secretKey := range gatewayKeys {
		allKeys[envKey] = secretKey
	}

	for envKey, secretKey := range allKeys {
		if value := os.Getenv(envKey); value != "" {
			sm.secrets[secretKey] = value
		}
	}
}

// loadTenantVaults loads tenant vaults from the vault directory
func (sm *SecretManager) loadTenantVaults(vaultPath string) error {
	if vaultPath == "" {
		return nil
	}

	// Create vault directory if it doesn't exist
	if err := os.MkdirAll(vaultPath, 0700); err != nil {
		return fmt.Errorf("failed to create vault directory: %w", err)
	}

	// Read all vault files
	entries, err := os.ReadDir(vaultPath)
	if err != nil {
		return fmt.Errorf("failed to read vault directory: %w", err)
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".vault") {
			continue
		}

		vaultFile := filepath.Join(vaultPath, entry.Name())
		vault, err := sm.loadTenantVault(vaultFile)
		if err != nil {
			return fmt.Errorf("failed to load vault %s: %w", vaultFile, err)
		}

		if vault != nil {
			sm.tenantVaults[vault.TenantID] = vault
		}
	}

	return nil
}

// loadTenantVault loads a single tenant vault file
func (sm *SecretManager) loadTenantVault(vaultFile string) (*TenantVault, error) {
	data, err := os.ReadFile(vaultFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read vault file: %w", err)
	}

	var vault TenantVault
	if err := yaml.Unmarshal(data, &vault); err != nil {
		return nil, fmt.Errorf("failed to parse vault file: %w", err)
	}

	// Decrypt secrets if they are encrypted
	if vault.Encrypted {
		if err := sm.decryptVaultSecrets(&vault); err != nil {
			return nil, fmt.Errorf("failed to decrypt vault secrets: %w", err)
		}
	}

	return &vault, nil
}

// GetSecret retrieves a secret by key
func (sm *SecretManager) GetSecret(key string) (string, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	value, exists := sm.secrets[key]
	return value, exists
}

// GetTenantSecret retrieves a secret for a specific tenant
func (sm *SecretManager) GetTenantSecret(tenantID, provider string) (string, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	vault, exists := sm.tenantVaults[tenantID]
	if !exists {
		return "", false
	}

	key, exists := vault.ProviderKeys[provider]
	return key, exists
}

// SetTenantSecret sets a secret for a specific tenant
func (sm *SecretManager) SetTenantSecret(tenantID, provider, secret string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	vault, exists := sm.tenantVaults[tenantID]
	if !exists {
		vault = &TenantVault{
			TenantID:      tenantID,
			ProviderKeys:  make(map[string]string),
			CustomSecrets: make(map[string]string),
			CreatedAt:     time.Now(),
			Encrypted:     true,
		}
		sm.tenantVaults[tenantID] = vault
	}

	vault.ProviderKeys[provider] = secret
	vault.UpdatedAt = time.Now()

	return sm.saveTenantVault(vault)
}

// saveTenantVault saves a tenant vault to disk
func (sm *SecretManager) saveTenantVault(vault *TenantVault) error {
	// Create a copy for encryption
	vaultCopy := *vault
	vaultCopy.ProviderKeys = make(map[string]string)
	vaultCopy.CustomSecrets = make(map[string]string)

	// Copy and encrypt secrets
	for k, v := range vault.ProviderKeys {
		encrypted, err := sm.encryptSecret(v)
		if err != nil {
			return fmt.Errorf("failed to encrypt provider key %s: %w", k, err)
		}
		vaultCopy.ProviderKeys[k] = encrypted
	}

	for k, v := range vault.CustomSecrets {
		encrypted, err := sm.encryptSecret(v)
		if err != nil {
			return fmt.Errorf("failed to encrypt custom secret %s: %w", k, err)
		}
		vaultCopy.CustomSecrets[k] = encrypted
	}

	vaultCopy.Encrypted = true

	// Marshal to YAML
	data, err := yaml.Marshal(&vaultCopy)
	if err != nil {
		return fmt.Errorf("failed to marshal vault: %w", err)
	}

	// Write to file using configured vault path
	vaultDir := sm.vaultPath
	if vaultDir == "" {
		vaultDir = "./vaults"
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(vaultDir, 0700); err != nil {
		return fmt.Errorf("failed to create vault directory: %w", err)
	}

	vaultFile := filepath.Join(vaultDir, fmt.Sprintf("%s.vault", vault.TenantID))
	if err := os.WriteFile(vaultFile, data, 0600); err != nil {
		return fmt.Errorf("failed to write vault file: %w", err)
	}

	return nil
}

// encryptSecret encrypts a secret using AES-GCM
func (sm *SecretManager) encryptSecret(plaintext string) (string, error) {
	if len(sm.encryptionKey) == 0 {
		return plaintext, nil // No encryption key available
	}

	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptSecret decrypts a secret using AES-GCM
func (sm *SecretManager) decryptSecret(ciphertext string) (string, error) {
	if len(sm.encryptionKey) == 0 {
		return ciphertext, nil // No encryption key available
	}

	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode ciphertext: %w", err)
	}

	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext_bytes := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext_bytes, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// decryptVaultSecrets decrypts all secrets in a vault
func (sm *SecretManager) decryptVaultSecrets(vault *TenantVault) error {
	// Decrypt provider keys
	for provider, encryptedKey := range vault.ProviderKeys {
		decrypted, err := sm.decryptSecret(encryptedKey)
		if err != nil {
			return fmt.Errorf("failed to decrypt provider key %s: %w", provider, err)
		}
		vault.ProviderKeys[provider] = decrypted
	}

	// Decrypt custom secrets
	for key, encryptedValue := range vault.CustomSecrets {
		decrypted, err := sm.decryptSecret(encryptedValue)
		if err != nil {
			return fmt.Errorf("failed to decrypt custom secret %s: %w", key, err)
		}
		vault.CustomSecrets[key] = decrypted
	}

	vault.Encrypted = false
	return nil
}

// RedactSecrets redacts secrets from text using compiled patterns
func (sm *SecretManager) RedactSecrets(text string) string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	result := text
	for _, pattern := range sm.redactionRegex {
		// Check if this is the generic API key pattern with capture groups
		if strings.Contains(pattern.String(), "(?i)(api[_-]?key|secret|token|password)") {
			result = pattern.ReplaceAllString(result, "${1}=[REDACTED]")
		} else {
			result = pattern.ReplaceAllString(result, "[REDACTED]")
		}
	}
	return result
}

// AddWatcher adds a configuration watcher for hot-reload notifications
func (sm *SecretManager) AddWatcher(watcher ConfigWatcher) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.watchers = append(sm.watchers, watcher)
}

// startHotReloadMonitor starts monitoring files for changes
func (sm *SecretManager) startHotReloadMonitor(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		sm.checkForConfigChanges()
	}
}

// checkForConfigChanges checks if any monitored files have changed
func (sm *SecretManager) checkForConfigChanges() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	for _, path := range sm.hotReloadPaths {
		info, err := os.Stat(path)
		if err != nil {
			continue // File might not exist yet
		}

		lastMod, exists := sm.lastModified[path]
		if !exists || info.ModTime().After(lastMod) {
			sm.lastModified[path] = info.ModTime()

			// Load and notify watchers
			if config, err := sm.loadConfigFile(path); err == nil {
				sm.notifyWatchers(path, config)
			}
		}
	}
}

// loadConfigFile loads a configuration file based on its extension
func (sm *SecretManager) loadConfigFile(path string) (interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config interface{}

	switch filepath.Ext(path) {
	case ".json":
		err = json.Unmarshal(data, &config)
	case ".yaml", ".yml":
		err = yaml.Unmarshal(data, &config)
	default:
		return nil, fmt.Errorf("unsupported config file format: %s", filepath.Ext(path))
	}

	return config, err
}

// notifyWatchers notifies all registered watchers of configuration changes
func (sm *SecretManager) notifyWatchers(path string, config interface{}) {
	for _, watcher := range sm.watchers {
		go func(w ConfigWatcher) {
			if err := w.OnConfigChange(path, config); err != nil {
				// Log error but don't stop other watchers
				fmt.Fprintf(os.Stderr, "Config watcher error for %s: %v\n", path, err)
			}
		}(watcher)
	}
}

// GetAllTenantVaults returns all tenant vaults (for admin purposes)
func (sm *SecretManager) GetAllTenantVaults() map[string]*TenantVault {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	// Return a copy to prevent external modification
	result := make(map[string]*TenantVault)
	for k, v := range sm.tenantVaults {
		vaultCopy := *v
		vaultCopy.ProviderKeys = make(map[string]string)
		vaultCopy.CustomSecrets = make(map[string]string)

		// Copy maps
		for pk, pv := range v.ProviderKeys {
			vaultCopy.ProviderKeys[pk] = pv
		}
		for ck, cv := range v.CustomSecrets {
			vaultCopy.CustomSecrets[ck] = cv
		}

		result[k] = &vaultCopy
	}

	return result
}

// Close shuts down the secret manager
func (sm *SecretManager) Close() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Clear sensitive data from memory
	for k := range sm.secrets {
		sm.secrets[k] = ""
		delete(sm.secrets, k)
	}

	for _, vault := range sm.tenantVaults {
		for k := range vault.ProviderKeys {
			vault.ProviderKeys[k] = ""
			delete(vault.ProviderKeys, k)
		}
		for k := range vault.CustomSecrets {
			vault.CustomSecrets[k] = ""
			delete(vault.CustomSecrets, k)
		}
	}

	// Clear encryption key
	for i := range sm.encryptionKey {
		sm.encryptionKey[i] = 0
	}
	sm.encryptionKey = nil

	return nil
}
