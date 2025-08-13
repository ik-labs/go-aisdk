package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/example/go-ai-sdk/internal/logging"
	"github.com/example/go-ai-sdk/internal/middleware"
)

func main() {
	// Create structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Create logging middleware
	loggingConfig := &logging.Config{
		Level:      slog.LevelInfo,
		RedactPII:  true,
		LogPrompts: false,
	}
	structuredLogger := logging.NewLogger(loggingConfig, logger.Handler())

	// Create a simple handler
	helloHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get request ID from context
		requestID := middleware.GetRequestID(r.Context())

		// Get logger from context
		ctxLogger := middleware.GetLogger(r.Context())
		if ctxLogger != nil {
			ctxLogger.Info("Processing hello request", "request_id", requestID)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Hello, World!", "request_id": "` + requestID + `"}`))
	})

	// Apply middleware chain
	handler := middleware.Chain(
		middleware.SecurityHeadersMiddleware,
		middleware.RequestIDMiddleware,
		middleware.LoggingMiddleware(structuredLogger),
		middleware.ErrorHandlingMiddleware(structuredLogger),
		middleware.TimeoutMiddleware(30*time.Second),
	)(helloHandler)

	// Create HTTP server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      handler,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	log.Printf("Starting server on :8080")
	log.Printf("Try: curl -H 'X-Request-ID: test-123' http://localhost:8080/")

	// Start server
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed to start: %v", err)
	}
}
