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
	// JWT token for browser clients (10-minute expiration)
	tenantID := "default"
	scopes := []string{"read", "write"}
	jwtSecret := "change-this-jwt-secret-in-production"

	// Generate JWT token
	token, err := auth.GenerateToken(tenantID, scopes, jwtSecret)
	if err != nil {
		log.Fatalf("Failed to generate JWT token: %v", err)
	}

	fmt.Printf("Generated JWT Token: %s\n", token)
	fmt.Printf("Token Length: %d characters\n\n", len(token))

	// Create a chat request
	chatRequest := types.ChatRequest{
		Messages: []types.Message{
			{
				Role: types.RoleUser,
				Content: []types.Content{
					{Type: "text", Data: "Hello from JWT client!"},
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
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Request-ID", "jwt-example-request-123")

	// Print the request headers for demonstration
	fmt.Printf("Request Headers:\n")
	fmt.Printf("Authorization: %s\n", req.Header.Get("Authorization"))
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

	// Example of streaming request
	fmt.Printf("\n--- Streaming Example ---\n")

	// Create streaming request
	streamRequest := chatRequest
	streamRequest.Stream = true

	streamRequestBody, err := json.Marshal(streamRequest)
	if err != nil {
		log.Fatalf("Failed to marshal stream request: %v", err)
	}

	streamReq, err := http.NewRequest("POST", "http://localhost:8080/v1/stream", bytes.NewReader(streamRequestBody))
	if err != nil {
		log.Fatalf("Failed to create stream request: %v", err)
	}

	streamReq.Header.Set("Content-Type", "application/json")
	streamReq.Header.Set("Authorization", "Bearer "+token)
	streamReq.Header.Set("X-Request-ID", "jwt-stream-request-123")
	streamReq.Header.Set("Accept", "text/event-stream")

	// Send streaming request
	streamResp, err := client.Do(streamReq)
	if err != nil {
		log.Fatalf("Failed to send stream request: %v", err)
	}
	defer streamResp.Body.Close()

	fmt.Printf("Stream Response Status: %s\n", streamResp.Status)
	fmt.Printf("Stream Response Headers:\n")
	for key, values := range streamResp.Header {
		for _, value := range values {
			fmt.Printf("  %s: %s\n", key, value)
		}
	}

	// Read streaming response (first few bytes for demonstration)
	streamBuffer := make([]byte, 1024)
	n, err := streamResp.Body.Read(streamBuffer)
	if err != nil && err != io.EOF {
		log.Printf("Error reading stream: %v", err)
	}

	if n > 0 {
		fmt.Printf("Stream Response (first %d bytes): %s\n", n, string(streamBuffer[:n]))
	}

	fmt.Printf("\n✅ JWT authentication example completed!\n")
}
