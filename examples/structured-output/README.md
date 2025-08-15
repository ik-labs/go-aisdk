# Structured Output Example

This example demonstrates how to generate and validate structured JSON outputs using the Go AI SDK with type-safe Go structs.

## Features Demonstrated

- **Schema Definition**: Defining output schemas as Go structs with JSON Schema tags
- **Strict Validation**: Enforcing exact JSON format compliance
- **Complex Types**: Nested structs, arrays, and enums
- **Validation Retry**: Handling validation failures with automatic retries
- **Multiple Examples**: Person profiles, recipes, and data analysis
- **Error Handling**: Comprehensive validation error management

## Prerequisites

- Go 1.23 or later
- OpenAI API key

## Setup

1. Set your OpenAI API key:
   ```bash
   export OPENAI_API_KEY="your-api-key"
   ```

2. Run the example:
   ```bash
   go run examples/structured-output/main.go
   ```

## Key Concepts

### Schema Definition
```go
type Person struct {
    Name       string   `json:"name" jsonschema:"description=Full name"`
    Age        int      `json:"age" jsonschema:"minimum=0,maximum=150"`
    Skills     []string `json:"skills" jsonschema:"description=List of skills"`
}
```

### Structured Output Validator
```go
validator := structured.New[Person](structured.Config{
    Strict: true, // Enforce strict JSON mode
})
```

### Request Configuration
```go
request := types.ChatRequest{
    Messages: messages,
    Model:    "gpt-4",
    JSONMode: true,
    ResponseFormat: map[string]interface{}{
        "type":   "json_object",
        "schema": validator.Schema(),
    },
}
```

### Validation and Parsing
```go
person, err := validator.Validate(responseText)
if err != nil {
    // Handle validation failure
    return fmt.Errorf("validation failed: %w", err)
}
// person is now a typed Go struct
```

## Examples Included

### 1. Person Profile Generation
Generates a complete person profile with validation for:
- Name (string)
- Age (integer with min/max constraints)
- Occupation (string)
- Skills (array of strings)
- Location (string)
- Bio (string)
- Experience (integer with minimum constraint)

### 2. Recipe Generation
Creates structured cooking recipes with:
- Basic recipe information
- Nested ingredient structures
- Step-by-step instructions
- Enum validation for difficulty levels
- Optional ingredients handling

### 3. Data Analysis Results
Generates complex analysis reports with:
- Multiple nested struct types
- Confidence scores with range validation
- Enum constraints for categorical data
- Arrays of structured findings and metrics

### 4. Validation Failure Handling
Demonstrates robust error handling:
- Retry logic for validation failures
- System message guidance for corrections
- Raw response debugging
- Graceful degradation strategies

## JSON Schema Features

The example showcases various JSON Schema features:

- **Type Constraints**: `string`, `integer`, `number`, `boolean`, `array`, `object`
- **Range Validation**: `minimum`, `maximum` for numbers
- **Enum Validation**: `enum=value1,enum=value2` for restricted choices
- **Required Fields**: All struct fields are required by default
- **Descriptions**: Human-readable field descriptions
- **Nested Objects**: Complex object hierarchies
- **Array Items**: Typed array elements

## Error Handling Patterns

### Validation Errors
```go
person, err := validator.Validate(responseText)
if err != nil {
    if validationErr, ok := err.(*structured.ValidationError); ok {
        fmt.Printf("Field: %s, Error: %s\n", validationErr.Path, validationErr.Message)
    }
    return err
}
```

### Retry Logic
```go
maxRetries := 3
for attempt := 1; attempt <= maxRetries; attempt++ {
    response, err := provider.Chat(ctx, request)
    if err != nil {
        return err
    }
    
    result, err := validator.Validate(response.Text)
    if err == nil {
        return result, nil // Success
    }
    
    // Add guidance for next attempt
    request.Messages = append(request.Messages, types.Message{
        Role: types.RoleSystem,
        Content: []types.Content{{
            Type: "text", 
            Data: fmt.Sprintf("Validation failed: %v. Please fix the format.", err),
        }},
    })
}
```

## Best Practices

1. **Use Descriptive Field Names**: Clear field names help the AI understand requirements
2. **Add JSON Schema Constraints**: Use `minimum`, `maximum`, `enum` for validation
3. **Provide Good Descriptions**: Help the AI understand what each field should contain
4. **Handle Validation Failures**: Implement retry logic with guidance messages
5. **Use Appropriate Models**: GPT-4 generally produces more consistent structured output
6. **Lower Temperature**: Use lower temperature (0.3-0.7) for more consistent formatting
7. **Test Edge Cases**: Validate your schemas with various inputs

## Customization

You can extend this example by:

- Adding more complex nested structures
- Implementing custom validation rules
- Creating domain-specific schemas
- Adding streaming structured output
- Integrating with databases or APIs
- Building validation middleware

## Next Steps

- Try the [basic chat example](../basic-chat/) for simple conversations
- See the [tools example](../tools-chat/) for function calling
- Check out the [Next.js integration](../nextjs-integration/) for web applications