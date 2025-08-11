package main

import (
	"flag"
	"fmt"
	"log"
	"os"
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

	// TODO: Initialize gateway server
	log.Println("Gateway server initialization not yet implemented")
}