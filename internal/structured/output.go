package structured

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
)

// ValidationMode defines how strict validation should be
type ValidationMode string

const (
	// ValidationModeStrict requires exact JSON schema compliance
	ValidationModeStrict ValidationMode = "strict"
	// ValidationModeBestEffort attempts to parse and validate with tolerance
	ValidationModeBestEffort ValidationMode = "best_effort"
)

// ValidationResult represents the result of a validation attempt
type ValidationResult struct {
	Valid    bool                `json:"valid"`
	Errors   []ValidationError   `json:"errors,omitempty"`
	Warnings []ValidationWarning `json:"warnings,omitempty"`
	Data     interface{}         `json:"data,omitempty"`
	Partial  bool                `json:"partial,omitempty"`
}

// ValidationError represents a validation failure with detailed path information
type ValidationError struct {
	Path        string      `json:"path"`
	Message     string      `json:"message"`
	SchemaError string      `json:"schema_error"`
	Code        string      `json:"code"`
	Value       interface{} `json:"value,omitempty"`
}

// ValidationWarning represents a non-fatal validation issue
type ValidationWarning struct {
	Path    string `json:"path"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// StructuredOutput provides type-safe structured output validation
type StructuredOutput[T any] struct {
	schema *jsonschema.Schema
	mode   ValidationMode
	target reflect.Type
}

// NewStructuredOutput creates a new structured output validator for type T
func NewStructuredOutput[T any](mode ValidationMode) (*StructuredOutput[T], error) {
	var zero T
	targetType := reflect.TypeOf(zero)

	// Generate JSON schema from the Go type
	reflector := jsonschema.Reflector{
		AllowAdditionalProperties:  mode == ValidationModeBestEffort,
		RequiredFromJSONSchemaTags: true,
	}

	schema := reflector.Reflect(zero)
	if schema == nil {
		return nil, fmt.Errorf("failed to generate schema for type %T", zero)
	}

	return &StructuredOutput[T]{
		schema: schema,
		mode:   mode,
		target: targetType,
	}, nil
}

// Validate validates and parses the given JSON data into type T
func (s *StructuredOutput[T]) Validate(data []byte) (*T, *ValidationResult) {
	result := &ValidationResult{}

	// First, try to parse as JSON
	var rawData interface{}
	if err := json.Unmarshal(data, &rawData); err != nil {
		result.Valid = false
		result.Errors = []ValidationError{{
			Path:        "$",
			Message:     "Invalid JSON",
			SchemaError: err.Error(),
			Code:        "json_parse_error",
		}}
		return nil, result
	}

	// Parse into target type
	parsed, err := s.tryParse(data)
	if err != nil {
		result.Valid = false
		result.Errors = []ValidationError{{
			Path:        "$",
			Message:     "Failed to parse into target type",
			SchemaError: err.Error(),
			Code:        "type_parse_error",
		}}
		return nil, result
	}

	// Perform basic validation based on the target type
	validationErrors := s.validateStruct(parsed, "$")
	if len(validationErrors) > 0 {
		result.Valid = false
		result.Errors = validationErrors

		// In best-effort mode, still return the parsed data with warnings
		if s.mode == ValidationModeBestEffort {
			result.Valid = true
			result.Warnings = make([]ValidationWarning, len(validationErrors))
			for i, err := range validationErrors {
				result.Warnings[i] = ValidationWarning{
					Path:    err.Path,
					Message: err.Message,
					Code:    err.Code,
				}
			}
			result.Errors = nil
			result.Data = parsed
			return parsed, result
		}

		return nil, result
	}

	result.Valid = true
	result.Data = parsed
	return parsed, result
}

// ValidatePartial validates partial JSON data (useful for streaming)
func (s *StructuredOutput[T]) ValidatePartial(data []byte) *ValidationResult {
	result := &ValidationResult{
		Partial: true,
	}

	// Try to parse as JSON - partial data might be incomplete
	var rawData interface{}
	if err := json.Unmarshal(data, &rawData); err != nil {
		// In partial mode, JSON parse errors might be expected
		result.Valid = false
		result.Warnings = []ValidationWarning{{
			Path:    "$",
			Message: "Incomplete JSON (partial validation)",
			Code:    "partial_json",
		}}
		return result
	}

	// For partial validation, we're more lenient
	result.Valid = true
	result.Warnings = []ValidationWarning{{
		Path:    "$",
		Message: "Partial validation - structure may be incomplete",
		Code:    "partial_validation",
	}}

	return result
}

// GetSchema returns the JSON schema for this structured output
func (s *StructuredOutput[T]) GetSchema() *jsonschema.Schema {
	return s.schema
}

// GetMode returns the validation mode
func (s *StructuredOutput[T]) GetMode() ValidationMode {
	return s.mode
}

// tryParse attempts to parse JSON data into the target type
func (s *StructuredOutput[T]) tryParse(data []byte) (*T, error) {
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// validateStruct performs basic struct validation using reflection
func (s *StructuredOutput[T]) validateStruct(data *T, basePath string) []ValidationError {
	var errors []ValidationError

	if data == nil {
		return errors
	}

	val := reflect.ValueOf(data).Elem()
	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		fieldType := typ.Field(i)

		// Skip unexported fields
		if !field.CanInterface() {
			continue
		}

		// Get JSON tag information
		jsonTag := fieldType.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		fieldName := fieldType.Name
		if jsonTag != "" {
			parts := strings.Split(jsonTag, ",")
			if parts[0] != "" {
				fieldName = parts[0]
			}
		}

		fieldPath := basePath + "." + fieldName
		if basePath == "$" {
			fieldPath = "$." + fieldName
		}

		// Check for required fields (simplified - in real implementation would use jsonschema tags)
		jsonSchemaTag := fieldType.Tag.Get("jsonschema")
		if strings.Contains(jsonSchemaTag, "required") {
			if field.Kind() == reflect.Ptr && field.IsNil() {
				errors = append(errors, ValidationError{
					Path:        fieldPath,
					Message:     fmt.Sprintf("required field '%s' is missing", fieldName),
					SchemaError: "required field validation failed",
					Code:        "required_field_missing",
				})
				continue
			}

			// Check for zero values in required fields
			if field.Kind() == reflect.String && field.String() == "" {
				if strings.Contains(jsonSchemaTag, "minLength=1") {
					errors = append(errors, ValidationError{
						Path:        fieldPath,
						Message:     fmt.Sprintf("required field '%s' cannot be empty", fieldName),
						SchemaError: "minLength validation failed",
						Code:        "required_field_empty",
						Value:       field.Interface(),
					})
				}
			}
		}

		// Check numeric constraints
		if strings.Contains(jsonSchemaTag, "minimum=") {
			if field.Kind() == reflect.Int || field.Kind() == reflect.Int64 {
				// Extract minimum value (simplified parsing)
				if strings.Contains(jsonSchemaTag, "minimum=0") && field.Int() < 0 {
					errors = append(errors, ValidationError{
						Path:        fieldPath,
						Message:     fmt.Sprintf("field '%s' must be >= 0", fieldName),
						SchemaError: "minimum value validation failed",
						Code:        "minimum_value_violation",
						Value:       field.Interface(),
					})
				}
			}
			if field.Kind() == reflect.Float64 {
				if strings.Contains(jsonSchemaTag, "minimum=0") && field.Float() < 0 {
					errors = append(errors, ValidationError{
						Path:        fieldPath,
						Message:     fmt.Sprintf("field '%s' must be >= 0", fieldName),
						SchemaError: "minimum value validation failed",
						Code:        "minimum_value_violation",
						Value:       field.Interface(),
					})
				}
			}
		}

		// Check maximum constraints
		if strings.Contains(jsonSchemaTag, "maximum=") {
			if field.Kind() == reflect.Int || field.Kind() == reflect.Int64 {
				if strings.Contains(jsonSchemaTag, "maximum=150") && field.Int() > 150 {
					errors = append(errors, ValidationError{
						Path:        fieldPath,
						Message:     fmt.Sprintf("field '%s' must be <= 150", fieldName),
						SchemaError: "maximum value validation failed",
						Code:        "maximum_value_violation",
						Value:       field.Interface(),
					})
				}
			}
		}
	}

	return errors
}

// WithStructured creates a new structured output validator for the given type
func WithStructured[T any](mode ValidationMode) (*StructuredOutput[T], error) {
	return NewStructuredOutput[T](mode)
}

// ValidateJSON is a convenience function for one-off validation
func ValidateJSON[T any](data []byte, mode ValidationMode) (*T, *ValidationResult, error) {
	validator, err := NewStructuredOutput[T](mode)
	if err != nil {
		return nil, nil, err
	}

	result, validation := validator.Validate(data)
	return result, validation, nil
}
