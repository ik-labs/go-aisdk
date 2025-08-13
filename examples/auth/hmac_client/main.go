package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/example/go-ai-sdk/internal/auth"
	"github.com/example/go-ai-sdk/internal/types"
)

func main() {
	// HMAC credentials for server-to-server communication
	credentials := &auth.HMACCredentials{
		AccessKey: "default_access_key",
		SecretKey: "default_secret_key_change_in_production",
		TenantID:  "default",
	}

	// Create a chat request
	chatRequest := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello, how are you?"},
				},
			},
		},
		Model:       "openai:gpt-4o-mini",
		MaxTokens:   100,
		Temperature: 0.7,
	}

	// Marshal request to JSON
	requestBody, err := json.Marshal(chatRequest)
	if err != nil {
		log.Fatalf("Failed to marshal request: %v", err)
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", "http://localhost:8080/v1/chat", bytes.NewReader(requestBody))
	if err != nil {
		log.Fatalf("Failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", "example-request-123")

	// Sign the request with HMAC
	if err := auth.SignRequest(req, requestBody, credentials); err != nil {
		log.Fatalf("Failed to sign request: %v", err)
	}

	// Print the signed headers for demonstration
	fmt.Printf("Signed Request Headers:\n")
	fmt.Printf("Authorization: %s\n", req.Header.Get("Authorization"))
	fmt.Printf("X-Timestamp: %s\n", req.Header.Get("X-Timestamp"))
	fmt.Printf("X-Request-ID: %s\n", req.Header.Get("X-Request-ID"))
	fmt.Printf("\n")

	// Send the request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Failed to send request: %v", err)
	}
	defer resp.Body.Close()

	// Read response
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("Failed to read response: %v", err)
	}

	fmt.Printf("Response Status: %s\n", resp.Status)
	fmt.Printf("Response Body: %s\n", string(responseBody))

	// Example with idempotency key
	fmt.Printf("\n--- Example with Idempotency Key ---\n")

	// Create another request with idempotency key
	req2, err := http.NewRequest("POST", "http://localhost:8080/v1/chat", bytes.NewReader(requestBody))
	if err != nil {
		log.Fatalf("Failed to create second request: %v", err)
	}

	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Request-ID", "example-request-124")
	req2.Header.Set("X-Idempotency-Key", "example-idempotency-key-123")

	// Sign the second request
	if err := auth.SignRequest(req2, requestBody, credentials); err != nil {
		log.Fatalf("Failed to sign second request: %v", err)
	}

	// Send first request with idempotency key
	resp2, err := client.Do(req2)
	if err != nil {
		log.Fatalf("Failed to send second request: %v", err)
	}
	defer resp2.Body.Close()

	responseBody2, err := io.ReadAll(resp2.Body)
	if err != nil {
		log.Fatalf("Failed to read second response: %v", err)
	}

	fmt.Printf("First Request Status: %s\n", resp2.Status)
	fmt.Printf("First Request Body: %s\n", string(responseBody2))

	// Send the same request again (should get cached response)
	req3, err := http.NewRequest("POST", "http://localhost:8080/v1/chat", bytes.NewReader(requestBody))
	if err != nil {
		log.Fatalf("Failed to create third request: %v", err)
	}

	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Request-ID", "example-request-125")
	req3.Header.Set("X-Idempotency-Key", "example-idempotency-key-123") // Same key

	if err := auth.SignRequest(req3, requestBody, credentials); err != nil {
		log.Fatalf("Failed to sign third request: %v", err)
	}

	resp3, err := client.Do(req3)
	if err != nil {
		log.Fatalf("Failed to send third request: %v", err)
	}
	defer resp3.Body.Close()

	responseBody3, err := io.ReadAll(resp3.Body)
	if err != nil {
		log.Fatalf("Failed to read third response: %v", err)
	}

	fmt.Printf("Second Request Status: %s\n", resp3.Status)
	fmt.Printf("Second Request Body: %s\n", string(responseBody3))
	fmt.Printf("Idempotency Replay Header: %s\n", resp3.Header.Get("X-Idempotency-Replay"))

	if resp3.Header.Get("X-Idempotency-Replay") == "true" {
		fmt.Printf("✅ Idempotency key worked! Got cached response.\n")
	}
}
