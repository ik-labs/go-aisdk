package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

const (
	// Idempotency key header
	IdempotencyKeyHeader = "X-Idempotency-Key"

	// TTL for idempotency keys (1 hour as per requirements)
	IdempotencyTTL = 1 * time.Hour
)

// IdempotencyManager manages idempotency keys and cached responses
type IdempotencyManager struct {
	store       map[string]*IdempotencyKey
	mutex       sync.RWMutex
	cleanupTick *time.Ticker
	stopCleanup chan struct{}
}

// NewIdempotencyManager creates a new idempotency manager
func NewIdempotencyManager() *IdempotencyManager {
	im := &IdempotencyManager{
		store:       make(map[string]*IdempotencyKey),
		cleanupTick: time.NewTicker(10 * time.Minute), // Cleanup every 10 minutes
		stopCleanup: make(chan struct{}),
	}

	// Start cleanup goroutine
	go im.cleanupExpired()

	return im
}

// Close stops the idempotency manager and cleanup goroutine
func (im *IdempotencyManager) Close() {
	close(im.stopCleanup)
	im.cleanupTick.Stop()
}

// GetOrStore retrieves an existing response or stores a new one
func (im *IdempotencyManager) GetOrStore(tenantID, key string, requestBody []byte, response []byte) (*IdempotencyKey, bool) {
	im.mutex.Lock()
	defer im.mutex.Unlock()

	// Create composite key with tenant scope
	compositeKey := fmt.Sprintf("%s:%s", tenantID, key)

	// Check if key exists and is not expired
	if existing, exists := im.store[compositeKey]; exists {
		if time.Now().Before(existing.ExpiresAt) {
			// Verify request body hash matches
			requestHash := computeBodyHash(requestBody)
			if existing.Hash == requestHash {
				return existing, true // Found existing response
			}
			// Hash mismatch - different request with same idempotency key
			// This is an error condition
			return nil, false
		}
		// Expired - remove it
		delete(im.store, compositeKey)
	}

	// Store new response
	now := time.Now()
	idempotencyKey := &IdempotencyKey{
		Key:       key,
		TenantID:  tenantID,
		Hash:      computeBodyHash(requestBody),
		Response:  response,
		CreatedAt: now,
		ExpiresAt: now.Add(IdempotencyTTL),
	}

	im.store[compositeKey] = idempotencyKey
	return idempotencyKey, false // New response stored
}

// Get retrieves an existing idempotency key
func (im *IdempotencyManager) Get(tenantID, key string, requestBody []byte) (*IdempotencyKey, bool) {
	im.mutex.RLock()
	defer im.mutex.RUnlock()

	compositeKey := fmt.Sprintf("%s:%s", tenantID, key)

	existing, exists := im.store[compositeKey]
	if !exists {
		return nil, false
	}

	// Check if expired
	if time.Now().After(existing.ExpiresAt) {
		return nil, false
	}

	// Verify request body hash matches
	requestHash := computeBodyHash(requestBody)
	if existing.Hash != requestHash {
		return nil, false // Hash mismatch
	}

	return existing, true
}

// Store stores a new idempotency key with response
func (im *IdempotencyManager) Store(tenantID, key string, requestBody []byte, response []byte) *IdempotencyKey {
	im.mutex.Lock()
	defer im.mutex.Unlock()

	compositeKey := fmt.Sprintf("%s:%s", tenantID, key)
	now := time.Now()

	idempotencyKey := &IdempotencyKey{
		Key:       key,
		TenantID:  tenantID,
		Hash:      computeBodyHash(requestBody),
		Response:  response,
		CreatedAt: now,
		ExpiresAt: now.Add(IdempotencyTTL),
	}

	im.store[compositeKey] = idempotencyKey
	return idempotencyKey
}

// Delete removes an idempotency key
func (im *IdempotencyManager) Delete(tenantID, key string) {
	im.mutex.Lock()
	defer im.mutex.Unlock()

	compositeKey := fmt.Sprintf("%s:%s", tenantID, key)
	delete(im.store, compositeKey)
}

// Stats returns statistics about the idempotency store
func (im *IdempotencyManager) Stats() map[string]interface{} {
	im.mutex.RLock()
	defer im.mutex.RUnlock()

	totalKeys := len(im.store)
	expiredKeys := 0
	now := time.Now()

	for _, key := range im.store {
		if now.After(key.ExpiresAt) {
			expiredKeys++
		}
	}

	return map[string]interface{}{
		"total_keys":   totalKeys,
		"expired_keys": expiredKeys,
		"active_keys":  totalKeys - expiredKeys,
	}
}

// cleanupExpired removes expired idempotency keys
func (im *IdempotencyManager) cleanupExpired() {
	for {
		select {
		case <-im.cleanupTick.C:
			im.performCleanup()
		case <-im.stopCleanup:
			return
		}
	}
}

// performCleanup removes expired keys from the store
func (im *IdempotencyManager) performCleanup() {
	im.mutex.Lock()
	defer im.mutex.Unlock()

	now := time.Now()
	expiredKeys := make([]string, 0)

	// Find expired keys
	for compositeKey, key := range im.store {
		if now.After(key.ExpiresAt) {
			expiredKeys = append(expiredKeys, compositeKey)
		}
	}

	// Remove expired keys
	for _, key := range expiredKeys {
		delete(im.store, key)
	}
}

// computeBodyHash computes SHA-256 hash of request body
func computeBodyHash(body []byte) string {
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}

// ValidateIdempotencyKey validates the format of an idempotency key
func ValidateIdempotencyKey(key string) error {
	if key == "" {
		return fmt.Errorf("idempotency key cannot be empty")
	}

	if len(key) > 255 {
		return fmt.Errorf("idempotency key too long (max 255 characters)")
	}

	// Check for valid characters (alphanumeric, hyphens, underscores)
	for _, char := range key {
		if !((char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_') {
			return fmt.Errorf("idempotency key contains invalid character: %c", char)
		}
	}

	return nil
}
