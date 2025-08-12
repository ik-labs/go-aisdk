package metrics

import (
	"sync"
	"time"

	"github.com/example/go-ai-sdk/internal/pricing"
	"github.com/example/go-ai-sdk/internal/tokenizer"
	"github.com/example/go-ai-sdk/internal/types"
)

// CostMetrics represents cost-related metrics
type CostMetrics struct {
	TotalCostUSD     float64 `json:"total_cost_usd"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	ActualCostUSD    float64 `json:"actual_cost_usd"`
	TotalTokens      int     `json:"total_tokens"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	RequestCount     int     `json:"request_count"`
	PricingVersion   string  `json:"pricing_version"`
}

// ProviderMetrics represents metrics for a specific provider
type ProviderMetrics struct {
	Provider string                 `json:"provider"`
	Models   map[string]CostMetrics `json:"models"`
	Total    CostMetrics            `json:"total"`
}

// CostCollector collects and aggregates cost metrics
type CostCollector struct {
	pricingManager   *pricing.PricingManager
	tokenizerManager *tokenizer.TokenizerManager
	usageTracker     *tokenizer.UsageTracker

	// Metrics storage
	providerMetrics map[string]*ProviderMetrics
	globalMetrics   CostMetrics

	mutex sync.RWMutex
}

// NewCostCollector creates a new cost metrics collector
func NewCostCollector(pm *pricing.PricingManager, tm *tokenizer.TokenizerManager) *CostCollector {
	return &CostCollector{
		pricingManager:   pm,
		tokenizerManager: tm,
		usageTracker:     tokenizer.NewUsageTracker(),
		providerMetrics:  make(map[string]*ProviderMetrics),
		globalMetrics:    CostMetrics{},
	}
}

// RecordRequest records a request with estimated token usage and cost
func (cc *CostCollector) RecordRequest(requestID, provider, model string, messages []types.Message) {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	// Estimate token usage
	estimatedUsage := cc.tokenizerManager.EstimateUsage(provider, model, messages, "")
	cc.usageTracker.RecordEstimated(requestID, estimatedUsage)

	// Calculate estimated cost
	costEstimate := cc.pricingManager.CalculateCost(estimatedUsage)
	costEstimate.Estimated = true

	// Update metrics
	cc.updateMetrics(provider, model, estimatedUsage, costEstimate, true)
}

// RecordResponse records the actual response with token usage and cost
func (cc *CostCollector) RecordResponse(requestID, provider, model string, usage types.Usage, completion string) {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	// Create actual token usage
	actualUsage := types.TokenUsage{
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		Model:            model,
		Provider:         provider,
	}

	// If provider didn't return usage, estimate completion tokens
	if usage.CompletionTokens == 0 && completion != "" {
		estimator, err := cc.tokenizerManager.GetEstimator(provider)
		if err == nil {
			actualUsage.CompletionTokens = estimator.EstimateCompletionTokens(completion)
		}
	}

	cc.usageTracker.RecordActual(requestID, actualUsage)

	// Calculate actual cost
	costEstimate := cc.pricingManager.CalculateCost(actualUsage)
	costEstimate.Estimated = false

	// Update metrics with actual cost (this is in addition to the estimated cost from RecordRequest)
	cc.updateActualMetrics(provider, model, actualUsage, costEstimate)
}

// RecordEstimatedResponse records a response where we only have estimates
func (cc *CostCollector) RecordEstimatedResponse(requestID, provider, model string, completion string) {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	// Get the estimated usage we recorded earlier
	estimatedUsage, _ := cc.usageTracker.GetUsage(requestID)

	// Update completion tokens if we have the completion text
	if completion != "" {
		estimator, err := cc.tokenizerManager.GetEstimator(provider)
		if err == nil {
			estimatedUsage.CompletionTokens = estimator.EstimateCompletionTokens(completion)
		}
	}

	// Update the estimated usage
	cc.usageTracker.RecordEstimated(requestID, estimatedUsage)

	// Calculate cost with updated estimates
	costEstimate := cc.pricingManager.CalculateCost(estimatedUsage)
	costEstimate.Estimated = true

	// This is still an estimate, so we don't need to subtract/add
	// The metrics were already updated in RecordRequest
}

// updateActualMetrics updates metrics with actual usage (separate from estimates)
func (cc *CostCollector) updateActualMetrics(provider, model string, usage types.TokenUsage, cost types.CostEstimate) {
	// Initialize provider metrics if needed
	if _, exists := cc.providerMetrics[provider]; !exists {
		cc.providerMetrics[provider] = &ProviderMetrics{
			Provider: provider,
			Models:   make(map[string]CostMetrics),
			Total:    CostMetrics{PricingVersion: cost.PricingVersion},
		}
	}

	providerMetric := cc.providerMetrics[provider]

	// Initialize model metrics if needed
	if _, exists := providerMetric.Models[model]; !exists {
		providerMetric.Models[model] = CostMetrics{PricingVersion: cost.PricingVersion}
	}

	modelMetric := providerMetric.Models[model]

	// Update model metrics with actual cost
	modelMetric.ActualCostUSD += cost.TotalCost
	modelMetric.PricingVersion = cost.PricingVersion

	providerMetric.Models[model] = modelMetric

	// Update provider totals
	providerMetric.Total.ActualCostUSD += cost.TotalCost
	providerMetric.Total.PricingVersion = cost.PricingVersion

	// Update global metrics
	cc.globalMetrics.ActualCostUSD += cost.TotalCost
	cc.globalMetrics.PricingVersion = cost.PricingVersion
}

// updateMetrics updates the internal metrics
func (cc *CostCollector) updateMetrics(provider, model string, usage types.TokenUsage, cost types.CostEstimate, isEstimate bool) {
	// Initialize provider metrics if needed
	if _, exists := cc.providerMetrics[provider]; !exists {
		cc.providerMetrics[provider] = &ProviderMetrics{
			Provider: provider,
			Models:   make(map[string]CostMetrics),
			Total:    CostMetrics{PricingVersion: cost.PricingVersion},
		}
	}

	providerMetric := cc.providerMetrics[provider]

	// Initialize model metrics if needed
	if _, exists := providerMetric.Models[model]; !exists {
		providerMetric.Models[model] = CostMetrics{PricingVersion: cost.PricingVersion}
	}

	modelMetric := providerMetric.Models[model]

	// Update model metrics
	modelMetric.TotalTokens += usage.PromptTokens + usage.CompletionTokens
	modelMetric.PromptTokens += usage.PromptTokens
	modelMetric.CompletionTokens += usage.CompletionTokens
	modelMetric.TotalCostUSD += cost.TotalCost
	modelMetric.RequestCount++
	modelMetric.PricingVersion = cost.PricingVersion

	if isEstimate {
		modelMetric.EstimatedCostUSD += cost.TotalCost
	} else {
		modelMetric.ActualCostUSD += cost.TotalCost
	}

	providerMetric.Models[model] = modelMetric

	// Update provider totals
	providerMetric.Total.TotalTokens += usage.PromptTokens + usage.CompletionTokens
	providerMetric.Total.PromptTokens += usage.PromptTokens
	providerMetric.Total.CompletionTokens += usage.CompletionTokens
	providerMetric.Total.TotalCostUSD += cost.TotalCost
	providerMetric.Total.RequestCount++
	providerMetric.Total.PricingVersion = cost.PricingVersion

	if isEstimate {
		providerMetric.Total.EstimatedCostUSD += cost.TotalCost
	} else {
		providerMetric.Total.ActualCostUSD += cost.TotalCost
	}

	// Update global metrics
	cc.globalMetrics.TotalTokens += usage.PromptTokens + usage.CompletionTokens
	cc.globalMetrics.PromptTokens += usage.PromptTokens
	cc.globalMetrics.CompletionTokens += usage.CompletionTokens
	cc.globalMetrics.TotalCostUSD += cost.TotalCost
	cc.globalMetrics.RequestCount++
	cc.globalMetrics.PricingVersion = cost.PricingVersion

	if isEstimate {
		cc.globalMetrics.EstimatedCostUSD += cost.TotalCost
	} else {
		cc.globalMetrics.ActualCostUSD += cost.TotalCost
	}
}

// GetGlobalMetrics returns global cost metrics
func (cc *CostCollector) GetGlobalMetrics() CostMetrics {
	cc.mutex.RLock()
	defer cc.mutex.RUnlock()
	return cc.globalMetrics
}

// GetProviderMetrics returns metrics for a specific provider
func (cc *CostCollector) GetProviderMetrics(provider string) (*ProviderMetrics, bool) {
	cc.mutex.RLock()
	defer cc.mutex.RUnlock()

	metrics, exists := cc.providerMetrics[provider]
	if !exists {
		return nil, false
	}

	// Return a copy to avoid race conditions
	copy := *metrics
	copy.Models = make(map[string]CostMetrics)
	for model, modelMetrics := range metrics.Models {
		copy.Models[model] = modelMetrics
	}

	return &copy, true
}

// GetAllProviderMetrics returns metrics for all providers
func (cc *CostCollector) GetAllProviderMetrics() map[string]*ProviderMetrics {
	cc.mutex.RLock()
	defer cc.mutex.RUnlock()

	result := make(map[string]*ProviderMetrics)
	for provider, metrics := range cc.providerMetrics {
		copy := *metrics
		copy.Models = make(map[string]CostMetrics)
		for model, modelMetrics := range metrics.Models {
			copy.Models[model] = modelMetrics
		}
		result[provider] = &copy
	}

	return result
}

// GetTokenizationAccuracy returns tokenization accuracy metrics
func (cc *CostCollector) GetTokenizationAccuracy() tokenizer.AccuracyMetrics {
	return cc.usageTracker.GetAccuracy()
}

// Reset resets all metrics (useful for testing)
func (cc *CostCollector) Reset() {
	cc.mutex.Lock()
	defer cc.mutex.Unlock()

	cc.providerMetrics = make(map[string]*ProviderMetrics)
	cc.globalMetrics = CostMetrics{}
	cc.usageTracker = tokenizer.NewUsageTracker()
}

// GetCostEstimate returns a cost estimate for a request without recording it
func (cc *CostCollector) GetCostEstimate(provider, model string, messages []types.Message, completion string) types.CostEstimate {
	// Estimate token usage
	estimatedUsage := cc.tokenizerManager.EstimateUsage(provider, model, messages, completion)

	// Calculate cost
	costEstimate := cc.pricingManager.CalculateCost(estimatedUsage)
	costEstimate.Estimated = true

	return costEstimate
}

// PrometheusMetrics represents metrics in Prometheus format
type PrometheusMetrics struct {
	LLMRequestsTotal      map[string]int     `json:"llm_requests_total"`
	LLMTokensTotal        map[string]int     `json:"llm_tokens_total"`
	LLMCostUSD            map[string]float64 `json:"llm_cost_usd"`
	LLMEstimationAccuracy map[string]float64 `json:"llm_estimation_accuracy"`
}

// GetPrometheusMetrics returns metrics formatted for Prometheus
func (cc *CostCollector) GetPrometheusMetrics() PrometheusMetrics {
	cc.mutex.RLock()
	defer cc.mutex.RUnlock()

	metrics := PrometheusMetrics{
		LLMRequestsTotal:      make(map[string]int),
		LLMTokensTotal:        make(map[string]int),
		LLMCostUSD:            make(map[string]float64),
		LLMEstimationAccuracy: make(map[string]float64),
	}

	for provider, providerMetrics := range cc.providerMetrics {
		for model, modelMetrics := range providerMetrics.Models {
			labels := provider + ":" + model

			metrics.LLMRequestsTotal[labels] = modelMetrics.RequestCount
			metrics.LLMTokensTotal[labels] = modelMetrics.TotalTokens
			metrics.LLMCostUSD[labels] = modelMetrics.TotalCostUSD
		}
	}

	// Add accuracy metrics
	accuracy := cc.usageTracker.GetAccuracy()
	metrics.LLMEstimationAccuracy["prompt"] = accuracy.PromptAccuracy
	metrics.LLMEstimationAccuracy["completion"] = accuracy.CompletionAccuracy

	return metrics
}

// CostSummary provides a high-level cost summary
type CostSummary struct {
	TotalCostUSD           float64           `json:"total_cost_usd"`
	EstimatedCostUSD       float64           `json:"estimated_cost_usd"`
	ActualCostUSD          float64           `json:"actual_cost_usd"`
	TotalRequests          int               `json:"total_requests"`
	TotalTokens            int               `json:"total_tokens"`
	AverageCostPerRequest  float64           `json:"average_cost_per_request"`
	AverageCostPer1KTokens float64           `json:"average_cost_per_1k_tokens"`
	TopProviders           []ProviderSummary `json:"top_providers"`
	PricingVersion         string            `json:"pricing_version"`
	Timestamp              time.Time         `json:"timestamp"`
}

// ProviderSummary provides a summary for a provider
type ProviderSummary struct {
	Provider   string  `json:"provider"`
	CostUSD    float64 `json:"cost_usd"`
	Requests   int     `json:"requests"`
	Tokens     int     `json:"tokens"`
	Percentage float64 `json:"percentage"`
}

// GetCostSummary returns a high-level cost summary
func (cc *CostCollector) GetCostSummary() CostSummary {
	cc.mutex.RLock()
	defer cc.mutex.RUnlock()

	summary := CostSummary{
		TotalCostUSD:     cc.globalMetrics.TotalCostUSD,
		EstimatedCostUSD: cc.globalMetrics.EstimatedCostUSD,
		ActualCostUSD:    cc.globalMetrics.ActualCostUSD,
		TotalRequests:    cc.globalMetrics.RequestCount,
		TotalTokens:      cc.globalMetrics.TotalTokens,
		PricingVersion:   cc.globalMetrics.PricingVersion,
		Timestamp:        time.Now(),
	}

	// Calculate averages
	if summary.TotalRequests > 0 {
		summary.AverageCostPerRequest = summary.TotalCostUSD / float64(summary.TotalRequests)
	}

	if summary.TotalTokens > 0 {
		summary.AverageCostPer1KTokens = summary.TotalCostUSD / float64(summary.TotalTokens) * 1000
	}

	// Calculate top providers
	var providers []ProviderSummary
	for provider, metrics := range cc.providerMetrics {
		providerSummary := ProviderSummary{
			Provider: provider,
			CostUSD:  metrics.Total.TotalCostUSD,
			Requests: metrics.Total.RequestCount,
			Tokens:   metrics.Total.TotalTokens,
		}

		if summary.TotalCostUSD > 0 {
			providerSummary.Percentage = (providerSummary.CostUSD / summary.TotalCostUSD) * 100
		}

		providers = append(providers, providerSummary)
	}

	// Sort providers by cost (simple bubble sort for small lists)
	for i := 0; i < len(providers)-1; i++ {
		for j := 0; j < len(providers)-i-1; j++ {
			if providers[j].CostUSD < providers[j+1].CostUSD {
				providers[j], providers[j+1] = providers[j+1], providers[j]
			}
		}
	}

	summary.TopProviders = providers
	return summary
}
