package auth

import (
	"fmt"
	"sync"
	"time"
)

// InMemoryTenantStore is a simple in-memory implementation of TenantStore
type InMemoryTenantStore struct {
	tenants     map[string]*TenantConfig
	credentials map[string]*HMACCredentials // accessKey -> credentials
	mutex       sync.RWMutex
}

// NewInMemoryTenantStore creates a new in-memory tenant store
func NewInMemoryTenantStore() *InMemoryTenantStore {
	return &InMemoryTenantStore{
		tenants:     make(map[string]*TenantConfig),
		credentials: make(map[string]*HMACCredentials),
	}
}

// GetTenant retrieves a tenant by ID
func (ts *InMemoryTenantStore) GetTenant(tenantID string) (*TenantConfig, error) {
	ts.mutex.RLock()
	defer ts.mutex.RUnlock()

	tenant, exists := ts.tenants[tenantID]
	if !exists {
		return nil, fmt.Errorf("tenant not found: %s", tenantID)
	}

	return tenant, nil
}

// GetTenantByAccessKey retrieves a tenant and credentials by access key
func (ts *InMemoryTenantStore) GetTenantByAccessKey(accessKey string) (*TenantConfig, *HMACCredentials, error) {
	ts.mutex.RLock()
	defer ts.mutex.RUnlock()

	credentials, exists := ts.credentials[accessKey]
	if !exists {
		return nil, nil, fmt.Errorf("access key not found: %s", accessKey)
	}

	tenant, exists := ts.tenants[credentials.TenantID]
	if !exists {
		return nil, nil, fmt.Errorf("tenant not found for access key: %s", accessKey)
	}

	return tenant, credentials, nil
}

// AddTenant adds a new tenant to the store
func (ts *InMemoryTenantStore) AddTenant(tenant *TenantConfig) error {
	ts.mutex.Lock()
	defer ts.mutex.Unlock()

	if tenant.ID == "" {
		return fmt.Errorf("tenant ID cannot be empty")
	}

	tenant.UpdatedAt = time.Now()
	ts.tenants[tenant.ID] = tenant

	return nil
}

// AddHMACCredentials adds HMAC credentials for a tenant
func (ts *InMemoryTenantStore) AddHMACCredentials(credentials *HMACCredentials) error {
	ts.mutex.Lock()
	defer ts.mutex.Unlock()

	if credentials.AccessKey == "" {
		return fmt.Errorf("access key cannot be empty")
	}

	if credentials.TenantID == "" {
		return fmt.Errorf("tenant ID cannot be empty")
	}

	// Verify tenant exists
	if _, exists := ts.tenants[credentials.TenantID]; !exists {
		return fmt.Errorf("tenant not found: %s", credentials.TenantID)
	}

	ts.credentials[credentials.AccessKey] = credentials

	return nil
}

// UpdateTenant updates an existing tenant
func (ts *InMemoryTenantStore) UpdateTenant(tenant *TenantConfig) error {
	ts.mutex.Lock()
	defer ts.mutex.Unlock()

	if _, exists := ts.tenants[tenant.ID]; !exists {
		return fmt.Errorf("tenant not found: %s", tenant.ID)
	}

	tenant.UpdatedAt = time.Now()
	ts.tenants[tenant.ID] = tenant

	return nil
}

// DeleteTenant removes a tenant and its credentials
func (ts *InMemoryTenantStore) DeleteTenant(tenantID string) error {
	ts.mutex.Lock()
	defer ts.mutex.Unlock()

	// Remove tenant
	delete(ts.tenants, tenantID)

	// Remove associated credentials
	for accessKey, creds := range ts.credentials {
		if creds.TenantID == tenantID {
			delete(ts.credentials, accessKey)
		}
	}

	return nil
}

// ListTenants returns all tenants
func (ts *InMemoryTenantStore) ListTenants() []*TenantConfig {
	ts.mutex.RLock()
	defer ts.mutex.RUnlock()

	tenants := make([]*TenantConfig, 0, len(ts.tenants))
	for _, tenant := range ts.tenants {
		tenants = append(tenants, tenant)
	}

	return tenants
}

// GetStats returns statistics about the tenant store
func (ts *InMemoryTenantStore) GetStats() map[string]interface{} {
	ts.mutex.RLock()
	defer ts.mutex.RUnlock()

	enabledTenants := 0
	for _, tenant := range ts.tenants {
		if tenant.Enabled {
			enabledTenants++
		}
	}

	return map[string]interface{}{
		"total_tenants":     len(ts.tenants),
		"enabled_tenants":   enabledTenants,
		"total_credentials": len(ts.credentials),
	}
}

// CreateDefaultTenant creates a default tenant for testing/development
func (ts *InMemoryTenantStore) CreateDefaultTenant() (*TenantConfig, *HMACCredentials, error) {
	tenantID := "default"
	accessKey := "default_access_key"
	secretKey := "default_secret_key_change_in_production"

	// Create tenant
	tenant := DefaultTenantConfig(tenantID)
	tenant.Name = "Default Tenant"

	if err := ts.AddTenant(tenant); err != nil {
		return nil, nil, err
	}

	// Create credentials
	credentials := &HMACCredentials{
		AccessKey: accessKey,
		SecretKey: secretKey,
		TenantID:  tenantID,
	}

	if err := ts.AddHMACCredentials(credentials); err != nil {
		return nil, nil, err
	}

	return tenant, credentials, nil
}
