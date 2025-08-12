package pricing

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/example/go-ai-sdk/internal/types"
)

//go:embed pricing_tables/2024-01.json
var pricingTable202401 []byte

//go:embed pricing_tables/2024-02.json
var pricingTable202402 []byte

// PricingTable represents a versioned pricing configuration
type PricingTable struct {
	Version   string                     `json:"version"`
	Currency  string                     `json:"currency"`
	Providers map[string]ProviderPricing `json:"providers"`
}

// ProviderPricing represents pricing for a specific provider
type ProviderPricing struct {
	Models map[string]ModelPricing `json:"models"`
}

// ModelPricing represents pricing for a specific model
type ModelPricing struct {
	PromptCostPer1K     float64 `json:"prompt_cost_per_1k"`
	CompletionCostPer1K float64 `json:"completion_cost_per_1k"`
}

// PricingManager manages versioned pricing tables
type PricingManager struct {
	tables         map[string]*PricingTable
	currentVersion string
	mutex          sync.RWMutex
}

// NewPricingManager creates a new pricing manager with embedded tables
func NewPricingManager() (*PricingManager, error) {
	pm := &PricingManager{
		tables: make(map[string]*PricingTable),
	}

	// Load embedded pricing tables
	if err := pm.loadEmbeddedTable("2024-01", pricingTable202401); err != nil {
		return nil, fmt.Errorf("failed to load pricing table 2024-01: %w", err)
	}

	if err := pm.loadEmbeddedTable("2024-02", pricingTable202402); err != nil {
		return nil, fmt.Errorf("failed to load pricing table 2024-02: %w", err)
	}

	// Set the latest version as current
	pm.currentVersion = "2024-02"

	return pm, nil
}

// loadEmbeddedTable loads a pricing table from embedded data
func (pm *PricingManager) loadEmbeddedTable(version string, data []byte) error {
	var table PricingTable
	if err := json.Unmarshal(data, &table); err != nil {
		return fmt.Errorf("failed to unmarshal pricing table: %w", err)
	}

	pm.tables[version] = &table
	return nil
}

// LoadCustomTable loads a custom pricing table from JSON data
func (pm *PricingManager) LoadCustomTable(data []byte) error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	var table PricingTable
	if err := json.Unmarshal(data, &table); err != nil {
		return fmt.Errorf("failed to unmarshal custom pricing table: %w", err)
	}

	if table.Version == "" {
		return fmt.Errorf("pricing table version is required")
	}

	pm.tables[table.Version] = &table
	return nil
}

// SetCurrentVersion sets the current pricing version
func (pm *PricingManager) SetCurrentVersion(version string) error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	if _, exists := pm.tables[version]; !exists {
		return fmt.Errorf("pricing table version %s not found", version)
	}

	pm.currentVersion = version
	return nil
}

// GetCurrentVersion returns the current pricing version
func (pm *PricingManager) GetCurrentVersion() string {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()
	return pm.currentVersion
}

// CalculateCost calculates the cost for given token usage
func (pm *PricingManager) CalculateCost(usage types.TokenUsage) types.CostEstimate {
	return pm.CalculateCostWithVersion(usage, pm.GetCurrentVersion())
}

// CalculateCostWithVersion calculates cost using a specific pricing version
func (pm *PricingManager) CalculateCostWithVersion(usage types.TokenUsage, version string) types.CostEstimate {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	table, exists := pm.tables[version]
	if !exists {
		// Fallback to current version if specified version not found
		table = pm.tables[pm.currentVersion]
		version = pm.currentVersion
	}

	provider := strings.ToLower(usage.Provider)
	providerPricing, exists := table.Providers[provider]
	if !exists {
		// Return zero cost if provider not found
		return types.CostEstimate{
			PromptCost:     0,
			CompletionCost: 0,
			TotalCost:      0,
			Currency:       table.Currency,
			Estimated:      true,
			PricingVersion: version,
		}
	}

	// Find model pricing (support wildcard matching for providers like Ollama)
	var modelPricing ModelPricing
	modelFound := false

	// First try exact match
	if pricing, exists := providerPricing.Models[usage.Model]; exists {
		modelPricing = pricing
		modelFound = true
	} else {
		// Try wildcard match
		if pricing, exists := providerPricing.Models["*"]; exists {
			modelPricing = pricing
			modelFound = true
		}
	}

	if !modelFound {
		// Return zero cost if model not found
		return types.CostEstimate{
			PromptCost:     0,
			CompletionCost: 0,
			TotalCost:      0,
			Currency:       table.Currency,
			Estimated:      true,
			PricingVersion: version,
		}
	}

	// Calculate costs
	promptCost := float64(usage.PromptTokens) / 1000.0 * modelPricing.PromptCostPer1K
	completionCost := float64(usage.CompletionTokens) / 1000.0 * modelPricing.CompletionCostPer1K
	totalCost := promptCost + completionCost

	return types.CostEstimate{
		PromptCost:     promptCost,
		CompletionCost: completionCost,
		TotalCost:      totalCost,
		Currency:       table.Currency,
		Estimated:      false, // Will be set by caller based on token estimation
		PricingVersion: version,
	}
}

// GetModelPricing returns pricing information for a specific model
func (pm *PricingManager) GetModelPricing(provider, model string) (*ModelPricing, string, error) {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	table := pm.tables[pm.currentVersion]
	providerPricing, exists := table.Providers[strings.ToLower(provider)]
	if !exists {
		return nil, pm.currentVersion, fmt.Errorf("provider %s not found in pricing table", provider)
	}

	// Try exact match first
	if pricing, exists := providerPricing.Models[model]; exists {
		return &pricing, pm.currentVersion, nil
	}

	// Try wildcard match
	if pricing, exists := providerPricing.Models["*"]; exists {
		return &pricing, pm.currentVersion, nil
	}

	return nil, pm.currentVersion, fmt.Errorf("model %s not found for provider %s", model, provider)
}

// GetAvailableVersions returns all available pricing versions
func (pm *PricingManager) GetAvailableVersions() []string {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	versions := make([]string, 0, len(pm.tables))
	for version := range pm.tables {
		versions = append(versions, version)
	}
	return versions
}

// ConvertCurrency converts cost from one currency to another
// For MVP, this is a placeholder that assumes USD
func (pm *PricingManager) ConvertCurrency(amount float64, fromCurrency, toCurrency string) (float64, error) {
	// For MVP, only support USD
	if fromCurrency != "USD" || toCurrency != "USD" {
		return 0, fmt.Errorf("currency conversion not supported in MVP, only USD is supported")
	}
	return amount, nil
}
