package structured

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/go-ai-sdk/internal/types"
)

func TestNewStructuredOutputProcessor(t *testing.T) {
	processor := NewStructuredOutputProcessor()
	assert.NotNil(t, processor)
	assert.NotNil(t, processor.validators)
}

func TestStructuredOutputProcessor_ProcessResponse_NoConfig(t *testing.T) {
	processor := NewStructuredOutputProcessor()
	ctx := context.Background()

	response := &types.ChatResponse{
		ID:    "test-response",
		Model: "test-model",
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{
						Type: "text",
						Data: "Hello, world!",
					},
				},
			},
		},
	}

	result, err := processor.ProcessResponse(ctx, response, nil)
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, response.ID, result.ID)
	assert.Nil(t, result.ValidationResult)
	assert.Nil(t, result.StructuredData)
}

func TestStructuredOutputProcessor_ProcessResponse_WithConfig(t *testing.T) {
	processor := NewStructuredOutputProcessor()
	ctx := context.Background()

	response := &types.ChatResponse{
		ID:    "test-response",
		Model: "test-model",
		Messages: []types.Message{
			{
				Role: types.RoleAssistant,
				Content: []types.Content{
					{
						Type: "text",
						Data: `{"name": "John", "age": 30}`,
					},
				},
			},
		},
	}

	config := &StructuredOutputConfig{
		Mode:           ValidationModeStrict,
		RetryOnFailure: false,
	}

	result, err := processor.ProcessResponse(ctx, response, config)
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotNil(t, result.ValidationResult)
	assert.True(t, result.ValidationResult.Valid) // Simplified implementation always returns valid
}

func TestStructuredOutputProcessor_ProcessStreamEvent_TokenEvent(t *testing.T) {
	processor := NewStructuredOutputProcessor()
	ctx := context.Background()

	event := &types.StreamEvent{
		Type:      types.EventTypeToken,
		RequestID: "test-request",
		Seq:       1,
		Model:     "test-model",
		Data: types.TokenEvent{
			Delta:     "Hello",
			RequestID: "test-request",
			Seq:       1,
			Model:     "test-model",
		},
		Timestamp: time.Now(),
	}

	config := &StructuredOutputConfig{
		Mode: ValidationModeStrict,
	}

	result, err := processor.ProcessStreamEvent(ctx, event, config)
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, event.Type, result.Type)
	assert.Equal(t, event.RequestID, result.RequestID)
}

func TestStructuredOutputProcessor_ProcessStreamEvent_ValidationFailedEvent(t *testing.T) {
	processor := NewStructuredOutputProcessor()
	ctx := context.Background()

	event := &types.StreamEvent{
		Type:      types.EventTypeValidationFailed,
		RequestID: "test-request",
		Seq:       5,
		Model:     "test-model",
		Data: types.ValidationFailedEvent{
			Path:        "$.name",
			Reason:      "required field missing",
			SchemaError: "validation failed",
		},
		Timestamp: time.Now(),
	}

	config := &StructuredOutputConfig{
		Mode: ValidationModeStrict,
	}

	result, err := processor.ProcessStreamEvent(ctx, event, config)
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotNil(t, result.ValidationResult)
	assert.False(t, result.ValidationResult.Valid)
	assert.Len(t, result.ValidationResult.Errors, 1)
	assert.Equal(t, "$.name", result.ValidationResult.Errors[0].Path)
}

func TestCreateValidationFailedEvent(t *testing.T) {
	validationResult := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Path:        "$.user.email",
				Message:     "invalid email format",
				SchemaError: "format validation failed",
				Code:        "format_error",
			},
		},
	}

	event := CreateValidationFailedEvent("req-123", 10, "gpt-4", validationResult)

	require.NotNil(t, event)
	assert.Equal(t, types.EventTypeValidationFailed, event.Type)
	assert.Equal(t, "req-123", event.RequestID)
	assert.Equal(t, 10, event.Seq)
	assert.Equal(t, "gpt-4", event.Model)

	eventData, ok := event.Data.(types.ValidationFailedEvent)
	require.True(t, ok)
	assert.Equal(t, "$.user.email", eventData.Path)
	assert.Equal(t, "invalid email format", eventData.Reason)
	assert.Equal(t, "format validation failed", eventData.SchemaError)
}

func TestCreateValidationFailedEvent_NoErrors(t *testing.T) {
	validationResult := &ValidationResult{
		Valid:  true,
		Errors: []ValidationError{},
	}

	event := CreateValidationFailedEvent("req-123", 10, "gpt-4", validationResult)
	assert.Nil(t, event)
}

func TestExtractStructuredOutputConfig_ResponseFormat(t *testing.T) {
	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		ResponseFormat: map[string]interface{}{
			"structured_mode":  "strict",
			"retry_on_failure": true,
			"max_retries":      float64(3),
			"schema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
	}

	config := ExtractStructuredOutputConfig(req)
	require.NotNil(t, config)
	assert.Equal(t, ValidationModeStrict, config.Mode)
	assert.True(t, config.RetryOnFailure)
	assert.Equal(t, 3, config.MaxRetries)
	assert.NotNil(t, config.Schema)
}

func TestExtractStructuredOutputConfig_JSONMode(t *testing.T) {
	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
		JSONMode: true,
	}

	config := ExtractStructuredOutputConfig(req)
	require.NotNil(t, config)
	assert.Equal(t, ValidationModeBestEffort, config.Mode)
	assert.False(t, config.RetryOnFailure)
}

func TestExtractStructuredOutputConfig_NoConfig(t *testing.T) {
	req := &types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello"},
				},
			},
		},
	}

	config := ExtractStructuredOutputConfig(req)
	assert.Nil(t, config)
}

func TestValidateWithRetry_Success(t *testing.T) {
	validJSON := `{
		"name": "Test Product",
		"price": 29.99,
		"in_stock": true
	}`

	result, validation, err := ValidateWithRetry[Product]([]byte(validJSON), ValidationModeStrict, 2)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.True(t, validation.Valid)
	assert.Equal(t, "Test Product", result.Name)
	assert.Equal(t, 29.99, result.Price)
}

func TestValidateWithRetry_FailureAfterRetries(t *testing.T) {
	invalidJSON := `{
		"name": "",
		"price": -10
	}`

	result, validation, err := ValidateWithRetry[Product]([]byte(invalidJSON), ValidationModeStrict, 2)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.NotNil(t, validation)
	assert.False(t, validation.Valid)
	assert.Contains(t, err.Error(), "validation failed after 3 attempts")
}

func TestStructuredRequest_Serialization(t *testing.T) {
	req := StructuredRequest{
		ChatRequest: types.ChatRequest{
			Messages: []types.Message{
				{
					Role: types.RoleUser,
					Content: []types.Content{
						{Type: "text", Data: "Hello"},
					},
				},
			},
			Model: "gpt-4",
		},
		StructuredOutput: &StructuredOutputConfig{
			Mode:           ValidationModeStrict,
			RetryOnFailure: true,
			MaxRetries:     3,
			Schema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"response": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
	}

	// Test JSON serialization
	data, err := json.Marshal(req)
	require.NoError(t, err)

	// Test JSON deserialization
	var decoded StructuredRequest
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, req.Model, decoded.Model)
	assert.Equal(t, req.StructuredOutput.Mode, decoded.StructuredOutput.Mode)
	assert.Equal(t, req.StructuredOutput.RetryOnFailure, decoded.StructuredOutput.RetryOnFailure)
	assert.Equal(t, req.StructuredOutput.MaxRetries, decoded.StructuredOutput.MaxRetries)
}

func TestStructuredResponse_Serialization(t *testing.T) {
	resp := StructuredResponse{
		ChatResponse: types.ChatResponse{
			ID:    "test-123",
			Model: "gpt-4",
			Messages: []types.Message{
				{
					Role: types.RoleAssistant,
					Content: []types.Content{
						{Type: "text", Data: "Hello!"},
					},
				},
			},
		},
		ValidationResult: &ValidationResult{
			Valid:  true,
			Errors: []ValidationError{},
		},
		StructuredData: map[string]interface{}{
			"response": "Hello!",
		},
	}

	// Test JSON serialization
	data, err := json.Marshal(resp)
	require.NoError(t, err)

	// Test JSON deserialization
	var decoded StructuredResponse
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, resp.ID, decoded.ID)
	assert.Equal(t, resp.Model, decoded.Model)
	assert.NotNil(t, decoded.ValidationResult)
	assert.True(t, decoded.ValidationResult.Valid)
	assert.NotNil(t, decoded.StructuredData)
}
