package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// JWT Header
type JWTHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// JWT Payload - matches internal/auth/types.go JWTClaims
type JWTPayload struct {
	TenantID  string    `json:"tenant_id"`
	Scopes    []string  `json:"scopes,omitempty"`
	IssuedAt  time.Time `json:"iat"`
	ExpiresAt time.Time `json:"exp"`
	Subject   string    `json:"sub,omitempty"`
}

func base64URLEncode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func generateJWT(secret string) (string, error) {
	// Create header
	header := JWTHeader{
		Alg: "HS256",
		Typ: "JWT",
	}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}

	// Create payload
	now := time.Now()
	payload := JWTPayload{
		TenantID:  "default",
		Scopes:    []string{"chat", "stream"},
		IssuedAt:  now,
		ExpiresAt: now.Add(10 * time.Minute), // 10 minutes expiration
		Subject:   "demo-user",
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	// Encode header and payload
	encodedHeader := base64URLEncode(headerJSON)
	encodedPayload := base64URLEncode(payloadJSON)

	// Create signature
	message := encodedHeader + "." + encodedPayload
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(message))
	signature := base64URLEncode(h.Sum(nil))

	// Combine all parts
	token := message + "." + signature

	return token, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <jwt-secret>\n", os.Args[0])
		os.Exit(1)
	}

	secret := os.Args[1]

	token, err := generateJWT(secret)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error generating JWT: %v\n", err)
		os.Exit(1)
	}

	fmt.Print(token)
}
