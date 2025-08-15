package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"

	"github.com/example/go-ai-sdk/internal/config"
	"github.com/example/go-ai-sdk/internal/gateway"
)

var (
	// Build information, set via ldflags
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"

	// Embedded default configurations
	//go:embed ../../configs/defaults.yaml
	defaultConfig []byte

	//go:embed ../../configs/pricing.json
	defaultPricing []byte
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
	// Perform startup validation checks
	if err := config.ValidateStartupChecks(); err != nil {
		return fmt.Errorf("startup validation failed: %w", err)
	}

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

	logger.Info("Starting go-ai-sdk gateway",
		"version", version,
		"commit", commit,
		"build_time", buildTime,
		"config_embedded", true,
	)

	// Load configuration with embedded defaults
	gatewayConfig, err := loadGatewayConfiguration(configFile, logger)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Override port if specified
	if port != "" {
		gatewayConfig.Port = port
	}

	// Create and start the gateway server
	server := gateway.NewServer(gatewayConfig, logger)

	logger.Info("Gateway server configured",
		"port", gatewayConfig.Port,
		"auth_enabled", gatewayConfig.Auth.Enabled,
		"cors_enabled", gatewayConfig.CORS.Enabled,
		"cache_enabled", gatewayConfig.Cache.Enabled,
		"metrics_enabled", gatewayConfig.Observability.Metrics.Enabled,
		"tracing_enabled", gatewayConfig.Observability.Tracing.Enabled,
	)

	// Run with graceful shutdown
	return gateway.RunWithGracefulShutdown(server, logger)
}

// loadGatewayConfiguration loads configuration from embedded defaults and environment
func loadGatewayConfiguration(configFile string, logger *slog.Logger) (*gateway.Config, error) {
	// Start with embedded default configuration
	config := gateway.DefaultConfig()

	// Load embedded defaults if no config file is provided
	if configFile == "" {
		logger.Info("Using embedded default configuration")
		if err := config.LoadFromYAML(defaultConfig); err != nil {
			return nil, fmt.Errorf("failed to load embedded defaults: %w", err)
		}
	} else {
		// Load from specified config file
		logger.Info("Loading configuration from file", "file", configFile)
		if err := config.LoadFromFile(configFile); err != nil {
			return nil, fmt.Errorf("failed to load config file: %w", err)
		}
	}

	// Override with environment variables
	if err := config.LoadFromEnvironment(); err != nil {
		return nil, fmt.Errorf("failed to load environment configuration: %w", err)
	}

	// Validate final configuration
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return config, nil
}
