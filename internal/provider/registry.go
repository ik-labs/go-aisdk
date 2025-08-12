package provider

import (
	"fmt"
	"sync"

	"github.com/example/go-ai-sdk/internal/types"
)

// ProviderInfo holds metadata about a registered provider
type ProviderInfo struct {
	Name         string       `json:"name"`
	Provider     Provider     `json:"-"` // Don't serialize the provider instance
	Capabilities Capabilities `json:"capabilities"`
	Models       []string     `json:"models"`
	Registered   bool         `json:"registered"`
}

// Registry manages provider registration and lookup with capability discovery
type Registry struct {
	providers map[string]*ProviderInfo
	mutex     sync.RWMutex
}

// NewRegistry creates a new provider registry
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]*ProviderInfo),
	}
}

// Register registers a provider with the given name and discovers its capabilities
func (r *Registry) Register(name string, provider Provider) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if _, exists := r.providers[name]; exists {
		return types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s already registered", name))
	}

	// Discover capabilities and models
	capabilities := provider.Capabilities()
	models := provider.Models()

	r.providers[name] = &ProviderInfo{
		Name:         name,
		Provider:     provider,
		Capabilities: capabilities,
		Models:       models,
		Registered:   true,
	}

	return nil
}

// Get retrieves a provider by name
func (r *Registry) Get(name string) (Provider, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	info, exists := r.providers[name]
	if !exists || !info.Registered {
		return nil, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not found", name))
	}

	return info.Provider, nil
}

// GetInfo retrieves provider information by name
func (r *Registry) GetInfo(name string) (*ProviderInfo, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	info, exists := r.providers[name]
	if !exists || !info.Registered {
		return nil, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not found", name))
	}

	// Return a copy to prevent external modification
	return &ProviderInfo{
		Name:         info.Name,
		Capabilities: info.Capabilities,
		Models:       append([]string(nil), info.Models...), // Copy slice
		Registered:   info.Registered,
	}, nil
}

// List returns all registered provider names
func (r *Registry) List() []string {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	names := make([]string, 0, len(r.providers))
	for name, info := range r.providers {
		if info.Registered {
			names = append(names, name)
		}
	}

	return names
}

// ListAll returns information about all registered providers
func (r *Registry) ListAll() []*ProviderInfo {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	infos := make([]*ProviderInfo, 0, len(r.providers))
	for _, info := range r.providers {
		if info.Registered {
			// Return copies to prevent external modification
			infos = append(infos, &ProviderInfo{
				Name:         info.Name,
				Capabilities: info.Capabilities,
				Models:       append([]string(nil), info.Models...), // Copy slice
				Registered:   info.Registered,
			})
		}
	}

	return infos
}

// GetByCapability returns providers that support specific capabilities
func (r *Registry) GetByCapability(requiredCapabilities Capabilities) []*ProviderInfo {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	var matching []*ProviderInfo

	for _, info := range r.providers {
		if !info.Registered {
			continue
		}

		if r.hasCapabilities(info.Capabilities, requiredCapabilities) {
			// Return a copy
			matching = append(matching, &ProviderInfo{
				Name:         info.Name,
				Capabilities: info.Capabilities,
				Models:       append([]string(nil), info.Models...), // Copy slice
				Registered:   info.Registered,
			})
		}
	}

	return matching
}

// GetByModel returns providers that support a specific model
func (r *Registry) GetByModel(model string) []*ProviderInfo {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	var matching []*ProviderInfo

	for _, info := range r.providers {
		if !info.Registered {
			continue
		}

		for _, supportedModel := range info.Models {
			if supportedModel == model {
				// Return a copy
				matching = append(matching, &ProviderInfo{
					Name:         info.Name,
					Capabilities: info.Capabilities,
					Models:       append([]string(nil), info.Models...), // Copy slice
					Registered:   info.Registered,
				})
				break
			}
		}
	}

	return matching
}

// GetCapabilities returns the capabilities for a provider
func (r *Registry) GetCapabilities(name string) (Capabilities, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	info, exists := r.providers[name]
	if !exists || !info.Registered {
		return Capabilities{}, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not found", name))
	}

	return info.Capabilities, nil
}

// UpdateCapabilities refreshes the capabilities for a registered provider
func (r *Registry) UpdateCapabilities(name string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	info, exists := r.providers[name]
	if !exists || !info.Registered {
		return types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not found", name))
	}

	// Refresh capabilities and models
	info.Capabilities = info.Provider.Capabilities()
	info.Models = info.Provider.Models()

	return nil
}

// Unregister removes a provider from the registry
func (r *Registry) Unregister(name string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	info, exists := r.providers[name]
	if !exists || !info.Registered {
		return types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("provider %s not registered", name))
	}

	info.Registered = false
	return nil
}

// hasCapabilities checks if provider capabilities meet requirements
func (r *Registry) hasCapabilities(provider, required Capabilities) bool {
	// Check boolean capabilities
	if required.Tools && !provider.Tools {
		return false
	}
	if required.JSONMode && !provider.JSONMode {
		return false
	}
	if required.Vision && !provider.Vision {
		return false
	}
	if required.ParallelToolCalls && !provider.ParallelToolCalls {
		return false
	}

	// Check max tokens (provider must support at least the required amount)
	if required.MaxTokens > 0 && provider.MaxTokens > 0 && provider.MaxTokens < required.MaxTokens {
		return false
	}

	// Check stream granularity (exact match required if specified)
	if required.StreamGranularity != "" && provider.StreamGranularity != required.StreamGranularity {
		return false
	}

	return true
}
