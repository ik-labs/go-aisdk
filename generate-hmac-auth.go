package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"os"
	"time"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintf(os.Stderr, "Usage: %s <hmac-key> <tenant-id> <method> [url-path]\n", os.Args[0])
		os.Exit(1)
	}

	hmacKey := os.Args[1]
	tenantID := os.Args[2]
	method := os.Args[3]
	urlPath := "/v1/chat"
	if len(os.Args) > 4 {
		urlPath = os.Args[4]
	}

	// Generate HMAC signature
	timestamp := time.Now().Unix()

	// Create the string to sign: METHOD\nPATH\nTIMESTAMP
	stringToSign := fmt.Sprintf("%s\n%s\n%d", method, urlPath, timestamp)

	// Create HMAC signature
	h := hmac.New(sha256.New, []byte(hmacKey))
	h.Write([]byte(stringToSign))
	signature := fmt.Sprintf("%x", h.Sum(nil))

	// Output the authorization header
	authHeader := fmt.Sprintf("HMAC-SHA256 Credential=%s,SignedHeaders=host;x-timestamp,Signature=%s", tenantID, signature)

	fmt.Printf("Authorization: %s\n", authHeader)
	fmt.Printf("X-Timestamp: %d\n", timestamp)
	fmt.Printf("Host: localhost:8080\n")
}
