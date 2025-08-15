// Package main demonstrates structured output validation with the Go AI SDK.
//
// This example shows how to:
// - Define output schemas as Go structs
// - Use JSON Schema validation for AI responses
// - Handle validation failures with retries
// - Work with both strict and best-effort modes
//
// Usage:
//
//	export OPENAI_API_KEY="your-api-key"
//	go run examples/structured-output/main.go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/provider/openai"
	"github.com/example/go-ai-sdk/internal/structured"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// Get API key from environment
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Fatal("OPENAI_API_KEY environment variable is required")
	}

	// Create provider
	provider := openai.NewAdapter(openai.Config{
		APIKey: apiKey,
	})

	fmt.Println("=== Structured Output Examples ===")

	// Example 1: Person profile generation
	fmt.Println("\n1. Person Profile Generation")
	if err := personProfileExample(provider); err != nil {
		log.Printf("Person profile example failed: %v", err)
	}

	// Example 2: Recipe generation
	fmt.Println("\n2. Recipe Generation")
	if err := recipeGenerationExample(provider); err != nil {
		log.Printf("Recipe generation example failed: %v", err)
	}

	// Example 3: Data analysis results
	fmt.Println("\n3. Data Analysis Results")
	if err := dataAnalysisExample(provider); err != nil {
		log.Printf("Data analysis example failed: %v", err)
	}

	// Example 4: Validation failure handling
	fmt.Println("\n4. Validation Failure Handling")
	if err := validationFailureExample(provider); err != nil {
		log.Printf("Validation failure example failed: %v", err)
	}
}

// Person represents a person profile
type Person struct {
	Name       string   `json:"name" jsonschema:"description=Full name of the person"`
	Age        int      `json:"age" jsonschema:"description=Age in years,minimum=0,maximum=150"`
	Occupation string   `json:"occupation" jsonschema:"description=Job title or profession"`
	Skills     []string `json:"skills" jsonschema:"description=List of professional skills"`
	Location   string   `json:"location" jsonschema:"description=City and country of residence"`
	Bio        string   `json:"bio" jsonschema:"description=Brief biographical description"`
	Experience int      `json:"experience" jsonschema:"description=Years of professional experience,minimum=0"`
}

// personProfileExample demonstrates generating a structured person profile
func personProfileExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create structured output validator
	validator, err := structured.NewStructuredOutput[Person](structured.ValidationModeStrict)
	if err != nil {
		return fmt.Errorf("failed to create validator: %w", err)
	}

	// Create request with structured output
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Generate a profile for a fictional software engineer from Seattle"},
				},
			},
		},
		Model:    "gpt-4",
		JSONMode: true,
		ResponseFormat: map[string]interface{}{
			"type":   "json_object",
			"schema": validator.GetSchema(),
		},
		MaxTokens:   300,
		Temperature: 0.7,
	}

	// Send request
	response, err := provider.Chat(ctx, request)
	if err != nil {
		return fmt.Errorf("chat request failed: %w", err)
	}

	// Validate and parse structured output
	responseText := response.Messages[0].Content[0].Data.(string)
	person, validationResult := validator.Validate([]byte(responseText))
	if !validationResult.Valid {
		return fmt.Errorf("validation failed: %v", validationResult.Errors)
	}

	// Display results
	fmt.Printf("Generated Person Profile:\n")
	fmt.Printf("  Name: %s\n", person.Name)
	fmt.Printf("  Age: %d\n", person.Age)
	fmt.Printf("  Occupation: %s\n", person.Occupation)
	fmt.Printf("  Location: %s\n", person.Location)
	fmt.Printf("  Experience: %d years\n", person.Experience)
	fmt.Printf("  Skills: %v\n", person.Skills)
	fmt.Printf("  Bio: %s\n", person.Bio)
	fmt.Printf("  Usage: %d tokens, Cost: $%.4f\n", response.Usage.TotalTokens, response.Cost.USD)

	return nil
}

// Recipe represents a cooking recipe
type Recipe struct {
	Name         string       `json:"name" jsonschema:"description=Name of the recipe"`
	Description  string       `json:"description" jsonschema:"description=Brief description of the dish"`
	PrepTime     int          `json:"prep_time" jsonschema:"description=Preparation time in minutes,minimum=1"`
	CookTime     int          `json:"cook_time" jsonschema:"description=Cooking time in minutes,minimum=1"`
	Servings     int          `json:"servings" jsonschema:"description=Number of servings,minimum=1"`
	Difficulty   string       `json:"difficulty" jsonschema:"description=Difficulty level,enum=easy,enum=medium,enum=hard"`
	Ingredients  []Ingredient `json:"ingredients" jsonschema:"description=List of ingredients"`
	Instructions []string     `json:"instructions" jsonschema:"description=Step-by-step cooking instructions"`
	Tags         []string     `json:"tags" jsonschema:"description=Recipe tags like vegetarian, gluten-free, etc."`
}

type Ingredient struct {
	Name     string `json:"name" jsonschema:"description=Ingredient name"`
	Amount   string `json:"amount" jsonschema:"description=Amount needed (e.g., 2 cups, 1 tbsp)"`
	Optional bool   `json:"optional" jsonschema:"description=Whether this ingredient is optional"`
}

// recipeGenerationExample demonstrates generating a structured recipe
func recipeGenerationExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create structured output validator
	validator, err := structured.NewStructuredOutput[Recipe](structured.ValidationModeStrict)
	if err != nil {
		return fmt.Errorf("failed to create validator: %w", err)
	}

	// Create request
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Create a recipe for a simple vegetarian pasta dish that takes under 30 minutes"},
				},
			},
		},
		Model:    "gpt-4",
		JSONMode: true,
		ResponseFormat: map[string]interface{}{
			"type":   "json_object",
			"schema": validator.GetSchema(),
		},
		MaxTokens:   500,
		Temperature: 0.8,
	}

	// Send request
	response, err := provider.Chat(ctx, request)
	if err != nil {
		return fmt.Errorf("chat request failed: %w", err)
	}

	// Validate and parse
	responseText := response.Messages[0].Content[0].Data.(string)
	recipe, validationResult := validator.Validate([]byte(responseText))
	if !validationResult.Valid {
		return fmt.Errorf("validation failed: %v", validationResult.Errors)
	}

	// Display results
	fmt.Printf("Generated Recipe:\n")
	fmt.Printf("  Name: %s\n", recipe.Name)
	fmt.Printf("  Description: %s\n", recipe.Description)
	fmt.Printf("  Prep Time: %d minutes\n", recipe.PrepTime)
	fmt.Printf("  Cook Time: %d minutes\n", recipe.CookTime)
	fmt.Printf("  Servings: %d\n", recipe.Servings)
	fmt.Printf("  Difficulty: %s\n", recipe.Difficulty)
	fmt.Printf("  Tags: %v\n", recipe.Tags)

	fmt.Printf("  Ingredients:\n")
	for _, ingredient := range recipe.Ingredients {
		optional := ""
		if ingredient.Optional {
			optional = " (optional)"
		}
		fmt.Printf("    - %s: %s%s\n", ingredient.Name, ingredient.Amount, optional)
	}

	fmt.Printf("  Instructions:\n")
	for i, instruction := range recipe.Instructions {
		fmt.Printf("    %d. %s\n", i+1, instruction)
	}

	fmt.Printf("  Usage: %d tokens, Cost: $%.4f\n", response.Usage.TotalTokens, response.Cost.USD)

	return nil
}

// DataAnalysis represents analysis results
type DataAnalysis struct {
	Summary         string    `json:"summary" jsonschema:"description=Executive summary of the analysis"`
	KeyFindings     []Finding `json:"key_findings" jsonschema:"description=List of key findings"`
	Metrics         []Metric  `json:"metrics" jsonschema:"description=Important metrics and KPIs"`
	Trends          []Trend   `json:"trends" jsonschema:"description=Identified trends"`
	Recommendations []string  `json:"recommendations" jsonschema:"description=Actionable recommendations"`
	Confidence      float64   `json:"confidence" jsonschema:"description=Confidence level (0-1),minimum=0,maximum=1"`
}

type Finding struct {
	Title       string  `json:"title" jsonschema:"description=Finding title"`
	Description string  `json:"description" jsonschema:"description=Detailed description"`
	Impact      string  `json:"impact" jsonschema:"description=Impact level,enum=low,enum=medium,enum=high"`
	Confidence  float64 `json:"confidence" jsonschema:"description=Confidence in this finding (0-1),minimum=0,maximum=1"`
}

type Metric struct {
	Name   string  `json:"name" jsonschema:"description=Metric name"`
	Value  float64 `json:"value" jsonschema:"description=Metric value"`
	Unit   string  `json:"unit" jsonschema:"description=Unit of measurement"`
	Change string  `json:"change" jsonschema:"description=Change direction,enum=increase,enum=decrease,enum=stable"`
}

type Trend struct {
	Name        string `json:"name" jsonschema:"description=Trend name"`
	Direction   string `json:"direction" jsonschema:"description=Trend direction,enum=upward,enum=downward,enum=stable,enum=cyclical"`
	Strength    string `json:"strength" jsonschema:"description=Trend strength,enum=weak,enum=moderate,enum=strong"`
	Description string `json:"description" jsonschema:"description=Trend description"`
}

// dataAnalysisExample demonstrates generating structured data analysis
func dataAnalysisExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create structured output validator
	validator, err := structured.NewStructuredOutput[DataAnalysis](structured.ValidationModeStrict)
	if err != nil {
		return fmt.Errorf("failed to create validator: %w", err)
	}

	// Create request
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Analyze the following data: E-commerce sales increased 25% YoY, mobile traffic up 40%, conversion rate dropped 5%, customer acquisition cost increased 15%. Provide structured analysis."},
				},
			},
		},
		Model:    "gpt-4",
		JSONMode: true,
		ResponseFormat: map[string]interface{}{
			"type":   "json_object",
			"schema": validator.GetSchema(),
		},
		MaxTokens:   600,
		Temperature: 0.3, // Lower temperature for more consistent analysis
	}

	// Send request
	response, err := provider.Chat(ctx, request)
	if err != nil {
		return fmt.Errorf("chat request failed: %w", err)
	}

	// Validate and parse
	responseText := response.Messages[0].Content[0].Data.(string)
	analysis, validationResult := validator.Validate([]byte(responseText))
	if !validationResult.Valid {
		return fmt.Errorf("validation failed: %v", validationResult.Errors)
	}

	// Display results
	fmt.Printf("Data Analysis Results:\n")
	fmt.Printf("  Summary: %s\n", analysis.Summary)
	fmt.Printf("  Confidence: %.1f%%\n", analysis.Confidence*100)

	fmt.Printf("  Key Findings:\n")
	for _, finding := range analysis.KeyFindings {
		fmt.Printf("    - %s (%s impact, %.1f%% confidence)\n",
			finding.Title, finding.Impact, finding.Confidence*100)
		fmt.Printf("      %s\n", finding.Description)
	}

	fmt.Printf("  Metrics:\n")
	for _, metric := range analysis.Metrics {
		fmt.Printf("    - %s: %.2f %s (%s)\n",
			metric.Name, metric.Value, metric.Unit, metric.Change)
	}

	fmt.Printf("  Trends:\n")
	for _, trend := range analysis.Trends {
		fmt.Printf("    - %s: %s %s trend\n",
			trend.Name, trend.Strength, trend.Direction)
		fmt.Printf("      %s\n", trend.Description)
	}

	fmt.Printf("  Recommendations:\n")
	for i, rec := range analysis.Recommendations {
		fmt.Printf("    %d. %s\n", i+1, rec)
	}

	fmt.Printf("  Usage: %d tokens, Cost: $%.4f\n", response.Usage.TotalTokens, response.Cost.USD)

	return nil
}

// validationFailureExample demonstrates handling validation failures
func validationFailureExample(provider provider.Provider) error {
	ctx := context.Background()

	// Create a validator with strict requirements
	validator, err := structured.NewStructuredOutput[Person](structured.ValidationModeStrict)
	if err != nil {
		return fmt.Errorf("failed to create validator: %w", err)
	}

	// Create a request that might produce invalid output
	request := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Generate a person profile, but make the age field a string instead of a number"},
				},
			},
		},
		Model:    "gpt-3.5-turbo", // Use a model more likely to make mistakes
		JSONMode: true,
		ResponseFormat: map[string]interface{}{
			"type":   "json_object",
			"schema": validator.GetSchema(),
		},
		MaxTokens:   200,
		Temperature: 1.0, // Higher temperature for more variability
	}

	// Attempt validation with retry logic
	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		fmt.Printf("  Attempt %d/%d...\n", attempt, maxRetries)

		response, err := provider.Chat(ctx, request)
		if err != nil {
			return fmt.Errorf("chat request failed: %w", err)
		}

		// Try to validate
		responseText := response.Messages[0].Content[0].Data.(string)
		person, validationResult := validator.Validate([]byte(responseText))
		if !validationResult.Valid {
			fmt.Printf("    ❌ Validation failed: %v\n", validationResult.Errors)

			// Show the raw response for debugging
			fmt.Printf("    Raw response: %s\n", responseText)

			if attempt < maxRetries {
				// Add a system message to guide the model
				request.Messages = append(request.Messages, types.Message{
					Role: types.RoleSystem,
					Content: []types.Content{
						{Type: "text", Data: fmt.Sprintf("The previous response failed validation: %v. Please ensure all fields match the required types and constraints.", validationResult.Errors)},
					},
				})
				continue
			}

			return fmt.Errorf("validation failed after %d attempts: %v", maxRetries, validationResult.Errors)
		}

		// Success!
		fmt.Printf("    ✅ Validation successful!\n")
		fmt.Printf("    Generated: %s, age %d, %s\n", person.Name, person.Age, person.Occupation)
		fmt.Printf("    Usage: %d tokens, Cost: $%.4f\n", response.Usage.TotalTokens, response.Cost.USD)
		return nil
	}

	return fmt.Errorf("should not reach here")
}
