package main

import (
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"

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
	// Create logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Create server configuration
	config := gateway.DefaultConfig()
	if port != "" {
		config.Port = port
	}

	// TODO: Load configuration from file if provided
	if configFile != "" {
		logger.Info("Configuration file loading not yet implemented", "file", configFile)
		// Implementation will be added in task 8.3
	}

	// Create and start the gateway server
	server := gateway.NewServer(config, logger)

	logger.Info("Starting gateway server", "port", config.Port)

	// Run with graceful shutdown
	return gateway.RunWithGracefulShutdown(server, logger)
}
