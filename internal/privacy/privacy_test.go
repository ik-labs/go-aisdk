package privacy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestPrivacyManager_PIIDetection(t *testing.T) {
	config := DefaultPrivacyConfig()
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	tests := []struct {
		name          string
		input         string
		expectPII     bool
		expectedTypes []PIIType
	}{
		{
			name:          "Email detection",
			input:         "Contact me at john.doe@example.com for more info",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeEmail},
		},
		{
			name:          "Phone detection",
			input:         "Call me at 555-123-4567",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypePhone},
		},
		{
			name:          "SSN detection",
			input:         "My SSN is 123-45-6789",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeSSN},
		},
		{
			name:          "Credit card detection",
			input:         "Card number: 4111-1111-1111-1111",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeCreditCard},
		},
		{
			name:          "API key detection",
			input:         "Use API key sk-1234567890abcdef1234567890abcdef",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeAPIKey},
		},
		{
			name:          "Bearer token detection",
			input:         "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeBearerToken},
		},
		{
			name:          "Multiple PII types",
			input:         "Email: user@test.com, Phone: 555-123-4567",
			expectPII:     true,
			expectedTypes: []PIIType{PIITypeEmail, PIITypePhone},
		},
		{
			name:          "No PII",
			input:         "This is just regular text without any sensitive information",
			expectPII:     false,
			expectedTypes: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := pm.detectPII(tt.input)
			if err != nil {
				t.Fatalf("PII detection failed: %v", err)
			}

			if result.Found != tt.expectPII {
				t.Errorf("Expected PII found = %v, got %v", tt.expectPII, result.Found)
			}

			if tt.expectPII {
				if len(result.Locations) == 0 {
					t.Error("Expected PII locations but got none")
				}

				// Check that processed text is different from original
				if result.ProcessedText == tt.input {
					t.Error("Expected processed text to be different from original when PII is found")
				}

				// Verify PII types
				foundTypes := make(map[PIIType]bool)
				for _, loc := range result.Locations {
					foundTypes[loc.PIIType] = true
				}

				for _, expectedType := range tt.expectedTypes {
					if !foundTypes[expectedType] {
						t.Errorf("Expected PII type %s not found", expectedType)
					}
				}
			}
		})
	}
}

func TestPrivacyManager_ProcessPromptData(t *testing.T) {
	config := DefaultPrivacyConfig()
	config.LogPromptBodies = true // Enable for testing
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	// Create test request with PII
	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{
						Type: "text",
						Data: "My email is user@example.com and phone is 555-123-4567",
					},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "test-request-123",
		},
	}

	processed, err := pm.ProcessPromptData(context.Background(), req, "test-tenant")
	if err != nil {
		t.Fatalf("Failed to process prompt data: %v", err)
	}

	// Verify PII was detected
	if !processed.PIIDetected {
		t.Error("Expected PII to be detected")
	}

	// Verify processed text is different from original
	originalText := "My email is user@example.com and phone is 555-123-4567"
	if processed.ProcessedText == originalText {
		t.Error("Expected processed text to be different from original")
	}

	// Verify content hash is generated
	if processed.ContentHash == "" {
		t.Error("Expected content hash to be generated")
	}

	// Verify encryption if enabled
	if config.EnableEncryption && processed.EncryptedContent == nil {
		t.Error("Expected encrypted content when encryption is enabled")
	}

	// Verify loggable content
	if processed.LoggableContent == "" {
		t.Error("Expected loggable content to be set")
	}
}

func TestPrivacyManager_EncryptDecrypt(t *testing.T) {
	config := DefaultPrivacyConfig()
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	testData := "This is sensitive data that needs encryption"

	// Encrypt data
	encrypted, err := pm.encryptData(testData)
	if err != nil {
		t.Fatalf("Failed to encrypt data: %v", err)
	}

	// Verify encrypted data is different
	if encrypted.Data == testData {
		t.Error("Encrypted data should be different from original")
	}

	// Verify metadata
	if encrypted.Algorithm != "AES-256-GCM" {
		t.Errorf("Expected algorithm AES-256-GCM, got %s", encrypted.Algorithm)
	}

	if encrypted.KeyID == "" {
		t.Error("Expected key ID to be set")
	}

	// Decrypt data
	decrypted, err := pm.decryptData(encrypted)
	if err != nil {
		t.Fatalf("Failed to decrypt data: %v", err)
	}

	// Verify decrypted data matches original
	if decrypted != testData {
		t.Errorf("Decrypted data = %q, want %q", decrypted, testData)
	}
}

func TestPrivacyManager_HashOnlyMode(t *testing.T) {
	config := DefaultPrivacyConfig()
	config.LogPromptBodies = false
	config.HashOnlyMode = true
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{
						Type: "text",
						Data: "This is a test prompt",
					},
				},
			},
		},
		Metadata: types.RequestMetadata{
			RequestID: "test-request-123",
		},
	}

	processed, err := pm.ProcessPromptData(context.Background(), req, "test-tenant")
	if err != nil {
		t.Fatalf("Failed to process prompt data: %v", err)
	}

	// Verify hash-only mode
	if !strings.HasPrefix(processed.LoggableContent, "hash:") {
		t.Error("Expected loggable content to start with 'hash:' in hash-only mode")
	}

	if !strings.Contains(processed.LoggableContent, "size:") {
		t.Error("Expected loggable content to contain size information")
	}
}

func TestPrivacyManager_SecureDelete(t *testing.T) {
	// Create temporary file
	tempDir, err := os.MkdirTemp("", "secure_delete_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	testFile := filepath.Join(tempDir, "test_file.txt")
	testContent := "This is sensitive content that should be securely deleted"

	err = os.WriteFile(testFile, []byte(testContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	config := DefaultPrivacyConfig()
	config.SecureDeletionPasses = 2 // Reduce passes for faster testing
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	// Perform secure deletion
	err = pm.SecureDelete(testFile)
	if err != nil {
		t.Fatalf("Failed to securely delete file: %v", err)
	}

	// Verify file is deleted
	if _, err := os.Stat(testFile); !os.IsNotExist(err) {
		t.Error("File should be deleted after secure deletion")
	}
}

func TestPrivacyManager_RetentionPolicies(t *testing.T) {
	config := DefaultPrivacyConfig()
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	// Test getting retention policy
	policy := pm.GetRetentionPolicy(DataTypePrompts)
	if policy == nil {
		t.Fatal("Expected retention policy for prompts")
	}

	if policy.RetentionPeriod != 30*24*time.Hour {
		t.Errorf("Expected retention period 30 days, got %v", policy.RetentionPeriod)
	}

	// Test updating retention policy
	newPolicy := &RetentionPolicy{
		DataType:        DataTypePrompts,
		RetentionPeriod: 60 * 24 * time.Hour, // 60 days
		AutoDelete:      true,
		EncryptAtRest:   true,
		SecureDelete:    true,
	}

	pm.UpdateRetentionPolicy(DataTypePrompts, newPolicy)

	// Verify update
	updatedPolicy := pm.GetRetentionPolicy(DataTypePrompts)
	if updatedPolicy.RetentionPeriod != 60*24*time.Hour {
		t.Errorf("Expected updated retention period 60 days, got %v", updatedPolicy.RetentionPeriod)
	}
}

func TestPrivacyManager_DisabledFeatures(t *testing.T) {
	config := DefaultPrivacyConfig()
	config.EnablePIIDetection = false
	config.EnableEncryption = false
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}
	defer pm.Close()

	// Test with PII in text
	text := "My email is user@example.com"
	result, err := pm.detectPII(text)
	if err != nil {
		t.Fatalf("PII detection failed: %v", err)
	}

	// Should not detect PII when disabled
	if result.Found {
		t.Error("PII detection should be disabled")
	}

	// Processed text should be unchanged
	if result.ProcessedText != text {
		t.Error("Text should be unchanged when PII detection is disabled")
	}
}

func TestPrivacyManager_Close(t *testing.T) {
	config := DefaultPrivacyConfig()
	auditLogger := NewNoOpAuditLogger()

	pm, err := NewPrivacyManager(config, auditLogger)
	if err != nil {
		t.Fatalf("Failed to create privacy manager: %v", err)
	}

	// Close the privacy manager
	err = pm.Close()
	if err != nil {
		t.Fatalf("Failed to close privacy manager: %v", err)
	}

	// Verify encryption key is cleared
	if pm.encryptionKey != nil {
		t.Error("Encryption key should be cleared after close")
	}
}

func TestPrivacyManager_InvalidConfig(t *testing.T) {
	// Test with invalid PII detection rule
	config := DefaultPrivacyConfig()
	config.PIIDetectionRules = []*PIIDetectionRule{
		{
			Name:    "Invalid Pattern",
			Pattern: "[invalid-regex",
			Enabled: true,
		},
	}
	auditLogger := NewNoOpAuditLogger()

	_, err := NewPrivacyManager(config, auditLogger)
	if err == nil {
		t.Error("Expected error for invalid PII detection pattern")
	}

	if !strings.Contains(err.Error(), "PII detectors") {
		t.Errorf("Error should mention PII detectors, got: %v", err)
	}
}
