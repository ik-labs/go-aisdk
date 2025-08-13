package main

import (
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"

	"github.com/example/go-ai-sdk/internal/gateway"
)

var (
	// Build information, set via ldflags
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func main() {
	var (
		showVersion = flag.Bool("version", false, "Show version information")
		configFile  = flag.String("config", "", "Path to configuration file")
		port        = flag.String("port", "8080", "Port to listen on")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("go-ai-sdk gateway\n")
		fmt.Printf("Version: %s\n", version)
		fmt.Printf("Commit: %s\n", commit)
		fmt.Printf("Build Time: %s\n", buildTime)
		os.Exit(0)
	}

	log.Printf("Starting go-ai-sdk gateway version %s", version)
	log.Printf("Config file: %s", *configFile)
	log.Printf("Port: %s", *port)

	// Initialize gateway server with proper error handling
	if err := runGatewayServer(*configFile, *port); err != nil {
		log.Fatalf("Failed to start gateway server: %v", err)
	}
}

// runGatewayServer initializes and runs the gateway server
func runGatewayServer(configFile, port string) error {
	// Create structured logger with JSON output
	logLevel := slog.LevelInfo
	if level := os.Getenv("LOG_LEVEL"); level != "" {
		switch strings.ToLower(level) {
		case "debug":
			logLevel = slog.LevelDebug
		case "warn":
			logLevel = slog.LevelWarn
		case "error":
			logLevel = slog.LevelError
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     logLevel,
		AddSource: logLevel == slog.LevelDebug, // Add source info for debug level
	}))

	// Create server configuration
	config := gateway.DefaultConfig()
	if port != "" {
		config.Port = port
	}

	// Load configuration from environment variables
	if hmacKey := os.Getenv("GATEWAY_HMAC_KEY"); hmacKey != "" {
		config.Auth.HMACSecretKey = hmacKey
	}
	if jwtKey := os.Getenv("GATEWAY_JWT_KEY"); jwtKey != "" {
		config.Auth.JWTSecretKey = jwtKey
	}
	if authEnabled := os.Getenv("AUTH_ENABLED"); authEnabled == "false" {
		config.Auth.Enabled = false
	}
	if corsEnabled := os.Getenv("CORS_ENABLED"); corsEnabled == "true" {
		config.CORS.Enabled = true
		if origins := os.Getenv("CORS_ORIGINS"); origins != "" {
			config.CORS.AllowOrigins = strings.Split(origins, ",")
		}
	}

	// TODO: Load configuration from file if provided
	if configFile != "" {
		logger.Info("Configuration file loading not yet implemented", "file", configFile)
		// Implementation will be added in future tasks
	}

	// Create and start the gateway server
	server := gateway.NewServer(config, logger)

	logger.Info("Starting gateway server",
		"version", version,
		"port", config.Port,
		"auth_enabled", config.Auth.Enabled,
		"cors_enabled", config.CORS.Enabled,
	)

	// Run with graceful shutdown
	return gateway.RunWithGracefulShutdown(server, logger)
}
