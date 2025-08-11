package provider

import (
	"fmt"
	"sync"

	"github.com/example/go-ai-sdk/internal/types"
)

// Registry manages provider registration and lookup
type Registry struct {
	providers map[string]Provider
	mutex     sync.RWMutex
}

// NewRegistry creates a new provider registry
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

// Register registers a provider with the given name
func (r *Registry) Register(name string, provider Provider) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	
	if _, exists := r.providers[name]; exists {
		return types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s already registered", name))
	}
	
	r.providers[name] = provider
	return nil
}

// Get retrieves a provider by name
func (r *Registry) Get(name string) (Provider, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	
	provider, exists := r.providers[name]
	if !exists {
		return nil, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not found", name))
	}
	
	return provider, nil
}

// List returns all registered provider names
func (r *Registry) List() []string {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	
	names := make([]string, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	
	return names
}

// GetCapabilities returns the capabilities for a provider
func (r *Registry) GetCapabilities(name string) (Capabilities, error) {
	provider, err := r.Get(name)
	if err != nil {
		return Capabilities{}, err
	}
	
	return provider.Capabilities(), nil
}

// Unregister removes a provider from the registry
func (r *Registry) Unregister(name string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	
	if _, exists := r.providers[name]; !exists {
		return types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not registered", name))
	}
	
	delete(r.providers, name)
	return nil
}