package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSecretManager_RedactSecrets(t *testing.T) {
	// Create temporary directory for this test
	tempDir, err := os.MkdirTemp("", "redact_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir // Use clean temp directory
	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}
	defer sm.Close()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Bearer token",
			input:    "Authorization: Bearer sk-1234567890abcdef",
			expected: "Authorization: [REDACTED]",
		},
		{
			name:     "API key with sk- prefix",
			input:    "Using API key sk-1234567890abcdef1234567890abcdef",
			expected: "Using API key [REDACTED]",
		},
		{
			name:     "Generic API key",
			input:    "api_key=sk-1234567890abcdef",
			expected: "api_key=[REDACTED]",
		},
		{
			name:     "Email address",
			input:    "Contact us at support@example.com",
			expected: "Contact us at [REDACTED]",
		},
		{
			name:     "Phone number",
			input:    "Call us at 555-123-4567",
			expected: "Call us at [REDACTED]",
		},
		{
			name:     "Credit card",
			input:    "Card: 4111-1111-1111-1111",
			expected: "Card: [REDACTED]",
		},
		{
			name:     "SSN",
			input:    "SSN: 123-45-6789",
			expected: "SSN: [REDACTED]",
		},
		{
			name:     "No sensitive data",
			input:    "This is just regular text",
			expected: "This is just regular text",
		},
		{
			name:     "Multiple secrets",
			input:    "API key: sk-abc1234567890123456 and email: user@test.com",
			expected: "API key: [REDACTED] and email: [REDACTED]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sm.RedactSecrets(tt.input)
			if result != tt.expected {
				t.Errorf("RedactSecrets() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestSecretManager_EncryptDecrypt(t *testing.T) {
	// Create temporary directory for this test
	tempDir, err := os.MkdirTemp("", "encrypt_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir // Use clean temp directory
	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}
	defer sm.Close()

	testSecret := "sk-1234567890abcdef1234567890abcdef"

	// Encrypt the secret
	encrypted, err := sm.encryptSecret(testSecret)
	if err != nil {
		t.Fatalf("Failed to encrypt secret: %v", err)
	}

	// Verify it's different from the original
	if encrypted == testSecret {
		t.Error("Encrypted secret should be different from original")
	}

	// Decrypt the secret
	decrypted, err := sm.decryptSecret(encrypted)
	if err != nil {
		t.Fatalf("Failed to decrypt secret: %v", err)
	}

	// Verify it matches the original
	if decrypted != testSecret {
		t.Errorf("Decrypted secret = %q, want %q", decrypted, testSecret)
	}
}

func TestSecretManager_TenantVault(t *testing.T) {
	// Create temporary directory for vaults
	tempDir, err := os.MkdirTemp("", "vault_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir
	// Use a fixed encryption key for testing (32 bytes base64 encoded)
	config.EncryptionKey = "MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI=" // base64 encoded 32-byte key

	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}
	defer sm.Close()

	tenantID := "test-tenant"
	provider := "openai"
	secret := "sk-test1234567890abcdef"

	// Set tenant secret
	err = sm.SetTenantSecret(tenantID, provider, secret)
	if err != nil {
		t.Fatalf("Failed to set tenant secret: %v", err)
	}

	// Get tenant secret
	retrievedSecret, exists := sm.GetTenantSecret(tenantID, provider)
	if !exists {
		t.Fatal("Tenant secret not found")
	}

	if retrievedSecret != secret {
		t.Errorf("Retrieved secret = %q, want %q", retrievedSecret, secret)
	}

	// Verify vault file was created
	vaultFile := filepath.Join(tempDir, tenantID+".vault")
	if _, err := os.Stat(vaultFile); os.IsNotExist(err) {
		t.Error("Vault file was not created")
	}

	// Create new secret manager with same config to test loading from disk
	sm2, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create second secret manager: %v", err)
	}
	defer sm2.Close()

	// Verify secret is loaded from disk
	retrievedSecret2, exists := sm2.GetTenantSecret(tenantID, provider)
	if !exists {
		t.Fatal("Tenant secret not found after reload")
	}

	if retrievedSecret2 != secret {
		t.Errorf("Retrieved secret after reload = %q, want %q", retrievedSecret2, secret)
	}
}

func TestSecretManager_EnvironmentSecrets(t *testing.T) {
	// Create temporary directory for this test
	tempDir, err := os.MkdirTemp("", "env_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Set test environment variables
	testEnvVars := map[string]string{
		"OPENAI_API_KEY":    "sk-openai-test",
		"ANTHROPIC_API_KEY": "sk-anthropic-test",
		"GATEWAY_HMAC_KEY":  "hmac-test-key",
	}

	// Set environment variables
	for key, value := range testEnvVars {
		os.Setenv(key, value)
		defer os.Unsetenv(key)
	}

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir // Use clean temp directory
	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}
	defer sm.Close()

	// Test retrieving environment secrets
	tests := []struct {
		secretKey string
		expected  string
	}{
		{"openai_api_key", "sk-openai-test"},
		{"anthropic_api_key", "sk-anthropic-test"},
		{"gateway_hmac_key", "hmac-test-key"},
	}

	for _, tt := range tests {
		t.Run(tt.secretKey, func(t *testing.T) {
			secret, exists := sm.GetSecret(tt.secretKey)
			if !exists {
				t.Errorf("Secret %q not found", tt.secretKey)
				return
			}
			if secret != tt.expected {
				t.Errorf("Secret %q = %q, want %q", tt.secretKey, secret, tt.expected)
			}
		})
	}
}

func TestSecretManager_HotReload(t *testing.T) {
	// Create temporary directory for config files
	tempDir, err := os.MkdirTemp("", "hotreload_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	configFile := filepath.Join(tempDir, "test.json")

	// Create initial config file
	initialConfig := `{"test": "initial_value"}`
	err = os.WriteFile(configFile, []byte(initialConfig), 0644)
	if err != nil {
		t.Fatalf("Failed to write initial config: %v", err)
	}

	// Create separate vault directory
	vaultDir, err := os.MkdirTemp("", "vault_hotreload_test")
	if err != nil {
		t.Fatalf("Failed to create vault temp dir: %v", err)
	}
	defer os.RemoveAll(vaultDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = vaultDir // Use clean vault directory
	config.HotReloadPaths = []string{configFile}
	config.CheckInterval = 100 * time.Millisecond // Fast interval for testing

	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}
	defer sm.Close()

	// Create a test watcher
	watcherCalled := make(chan bool, 1)
	testWatcher := &testConfigWatcher{
		onChangeCalled: watcherCalled,
	}
	sm.AddWatcher(testWatcher)

	// Wait a bit for initial file scan
	time.Sleep(200 * time.Millisecond)

	// Update config file
	updatedConfig := `{"test": "updated_value"}`
	err = os.WriteFile(configFile, []byte(updatedConfig), 0644)
	if err != nil {
		t.Fatalf("Failed to write updated config: %v", err)
	}

	// Wait for hot reload to detect change
	select {
	case <-watcherCalled:
		// Success - watcher was called
	case <-time.After(1 * time.Second):
		t.Error("Hot reload did not detect config change within timeout")
	}
}

// testConfigWatcher implements ConfigWatcher for testing
type testConfigWatcher struct {
	onChangeCalled chan bool
}

func (w *testConfigWatcher) OnConfigChange(path string, config interface{}) error {
	select {
	case w.onChangeCalled <- true:
	default:
		// Channel full, ignore
	}
	return nil
}

func TestSecretManager_Close(t *testing.T) {
	// Create temporary directory for this test
	tempDir, err := os.MkdirTemp("", "close_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir // Use clean temp directory
	sm, err := NewSecretManager(config)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}

	// Add some secrets
	sm.secrets["test"] = "secret"

	// Close the secret manager
	err = sm.Close()
	if err != nil {
		t.Fatalf("Failed to close secret manager: %v", err)
	}

	// Verify secrets are cleared
	if len(sm.secrets) != 0 {
		t.Error("Secrets were not cleared after close")
	}

	// Verify encryption key is cleared
	if sm.encryptionKey != nil {
		t.Error("Encryption key was not cleared after close")
	}
}

func TestSecretManager_InvalidEncryptionKey(t *testing.T) {
	config := DefaultSecretManagerConfig()
	config.EncryptionKey = "invalid-key" // Not base64 or wrong length

	_, err := NewSecretManager(config)
	if err == nil {
		t.Error("Expected error for invalid encryption key")
	}

	if !strings.Contains(err.Error(), "encryption key") {
		t.Errorf("Error should mention encryption key, got: %v", err)
	}
}

func TestSecretManager_InvalidRedactionPattern(t *testing.T) {
	// Create temporary directory for this test
	tempDir, err := os.MkdirTemp("", "invalid_pattern_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	config := DefaultSecretManagerConfig()
	config.VaultPath = tempDir // Use clean temp directory
	config.RedactPatterns = []string{"[invalid-regex"}

	_, err = NewSecretManager(config)
	if err == nil {
		t.Error("Expected error for invalid redaction pattern")
	}

	if !strings.Contains(err.Error(), "redaction pattern") {
		t.Errorf("Error should mention redaction pattern, got: %v", err)
	}
}
