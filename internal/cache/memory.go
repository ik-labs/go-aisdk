package cache

import (
	"context"
	"sync"
	"time"
)

// MemoryStore implements CacheStore using in-memory storage
type MemoryStore struct {
	data   map[string]*memoryEntry
	mutex  sync.RWMutex
	ticker *time.Ticker
	done   chan struct{}
}

type memoryEntry struct {
	value     []byte
	expiresAt time.Time
}

// NewMemoryStore creates a new in-memory cache store
func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{
		data:   make(map[string]*memoryEntry),
		ticker: time.NewTicker(time.Minute), // Clean up expired entries every minute
		done:   make(chan struct{}),
	}

	// Start cleanup goroutine
	go store.cleanup()

	return store
}

// Get retrieves a value from the cache
func (m *MemoryStore) Get(ctx context.Context, key string) ([]byte, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	entry, exists := m.data[key]
	if !exists {
		return nil, ErrNotFound
	}

	// Check if expired
	if time.Now().After(entry.expiresAt) {
		// Remove expired entry (will be cleaned up by cleanup goroutine)
		return nil, ErrNotFound
	}

	// Return a copy to prevent external modification
	result := make([]byte, len(entry.value))
	copy(result, entry.value)
	return result, nil
}

// Set stores a value in the cache with TTL
func (m *MemoryStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	// Create a copy to prevent external modification
	valueCopy := make([]byte, len(value))
	copy(valueCopy, value)

	m.data[key] = &memoryEntry{
		value:     valueCopy,
		expiresAt: time.Now().Add(ttl),
	}

	return nil
}

// Delete removes a value from the cache
func (m *MemoryStore) Delete(ctx context.Context, key string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	delete(m.data, key)
	return nil
}

// Close shuts down the memory store
func (m *MemoryStore) Close() error {
	select {
	case <-m.done:
		// Already closed
		return nil
	default:
		close(m.done)
	}

	m.ticker.Stop()

	m.mutex.Lock()
	defer m.mutex.Unlock()

	// Clear all data
	m.data = make(map[string]*memoryEntry)

	return nil
}

// cleanup removes expired entries periodically
func (m *MemoryStore) cleanup() {
	for {
		select {
		case <-m.ticker.C:
			m.removeExpired()
		case <-m.done:
			return
		}
	}
}

// removeExpired removes all expired entries
func (m *MemoryStore) removeExpired() {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	now := time.Now()
	for key, entry := range m.data {
		if now.After(entry.expiresAt) {
			delete(m.data, key)
		}
	}
}

// Size returns the number of entries in the cache
func (m *MemoryStore) Size() int {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	return len(m.data)
}
