package main

import (
	"log"
	"log/slog"
	"os"
	"time"

	"github.com/example/go-ai-sdk/internal/gateway"
)

func main() {
	// Create structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Create server configuration
	config := gateway.DefaultConfig()
	config.Port = "8080"

	// Enable CORS for development (disabled by default for security)
	config.CORS.Enabled = true
	config.CORS.AllowOrigins = []string{"http://localhost:3000", "http://localhost:8080"}

	// Adjust timeouts for development
	config.ReadTimeout = 30 * time.Second
	config.WriteTimeout = 30 * time.Second
	config.IdleTimeout = 120 * time.Second

	logger.Info("Starting Go AI SDK Gateway",
		"port", config.Port,
		"cors_enabled", config.CORS.Enabled,
		"heartbeat_interval", config.HeartbeatInterval)

	// Create and start the gateway server
	server := gateway.NewServer(config, logger)

	// Run with graceful shutdown
	if err := gateway.RunWithGracefulShutdown(server, logger); err != nil {
		log.Fatalf("Gateway server failed: %v", err)
	}

	logger.Info("Gateway server stopped")
}
