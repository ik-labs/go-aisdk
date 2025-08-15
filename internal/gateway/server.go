package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/go-ai-sdk/internal/auth"
	"github.com/example/go-ai-sdk/internal/logging"
	"github.com/example/go-ai-sdk/internal/middleware"
	"github.com/example/go-ai-sdk/internal/provider"
	"github.com/example/go-ai-sdk/internal/router"
	"github.com/example/go-ai-sdk/internal/streaming"
	"github.com/example/go-ai-sdk/internal/types"
)

// Server represents the gateway HTTP server
type Server struct {
	httpServer      *http.Server
	router          *router.Router
	streamManager   *streaming.StreamManager
	authMiddleware  *auth.AuthMiddleware
	logger          *logging.Logger
	slogger         *slog.Logger
	config          *Config
	configLoaded    bool
	shutdownTimeout time.Duration
}

// Config holds the gateway server configuration
type Config struct {
	Port              string                        `yaml:"port" json:"port"`
	ReadTimeout       time.Duration                 `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout      time.Duration                 `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout       time.Duration                 `yaml:"idle_timeout" json:"idle_timeout"`
	ShutdownTimeout   time.Duration                 `yaml:"shutdown_timeout" json:"shutdown_timeout"`
	MaxRequestSize    int64                         `yaml:"max_request_size" json:"max_request_size"`
	HeartbeatInterval time.Duration                 `yaml:"heartbeat_interval" json:"heartbeat_interval"`
	StreamConfig      streaming.StreamManagerConfig `yaml:"stream_config" json:"stream_config"`
	CORS              CORSConfig                    `yaml:"cors" json:"cors"`
	Auth              AuthConfig                    `yaml:"auth" json:"auth"`
}

// AuthConfig holds authentication configuration
type AuthConfig struct {
	HMACSecretKey string `yaml:"hmac_secret_key" json:"hmac_secret_key"`
	JWTSecretKey  string `yaml:"jwt_secret_key" json:"jwt_secret_key"`
	Enabled       bool   `yaml:"enabled" json:"enabled"`
}

// CORSConfig holds CORS configuration
type CORSConfig struct {
	Enabled          bool     `yaml:"enabled" json:"enabled"`
	AllowOrigins     []string `yaml:"allow_origins" json:"allow_origins"`
	AllowHeaders     []string `yaml:"allow_headers" json:"allow_headers"`
	AllowMethods     []string `yaml:"allow_methods" json:"allow_methods"`
	AllowCredentials bool     `yaml:"allow_credentials" json:"allow_credentials"`
	MaxAge           int      `yaml:"max_age" json:"max_age"` // Preflight cache duration in seconds
}

// DefaultConfig returns default server configuration
func DefaultConfig() *Config {
	return &Config{
		Port:              "8080",
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ShutdownTimeout:   30 * time.Second,
		MaxRequestSize:    256 * 1024, // 256KB
		HeartbeatInterval: 20 * time.Second,
		StreamConfig:      streaming.DefaultStreamManagerConfig(),
		CORS: CORSConfig{
			Enabled:          false,      // Disabled by default for security
			AllowOrigins:     []string{}, // Empty allowlist - must be explicitly configured
			AllowHeaders:     []string{"Content-Type", "Authorization", "X-Request-ID", "X-Idempotency-Key", "X-Timestamp", "X-Event-Stream-Version"},
			AllowMethods:     []string{"GET", "POST", "OPTIONS"},
			AllowCredentials: true,  // Required for JWT authentication from browsers
			MaxAge:           86400, // 24 hours preflight cache
		},
		Auth: AuthConfig{
			HMACSecretKey: "change-this-hmac-secret-in-production",
			JWTSecretKey:  "change-this-jwt-secret-in-production",
			Enabled:       true,
		},
	}
}

// NewServer creates a new gateway server
func NewServer(config *Config, slogger *slog.Logger) *Server {
	if config == nil {
		config = DefaultConfig()
	}
	if slogger == nil {
		slogger = slog.Default()
	}

	// Override port from environment if set (PaaS compatibility)
	if port := os.Getenv("PORT"); port != "" {
		config.Port = port
	}

	// Create structured logger
	loggingConfig := &logging.Config{
		Level:      slog.LevelInfo,
		RedactPII:  true,
		LogPrompts: false, // Hash + metadata only by default
	}

	// Override from environment
	if os.Getenv("LOG_PROMPTS") == "true" {
		loggingConfig.LogPrompts = true
	}

	logger := logging.NewLogger(loggingConfig, slogger.Handler())

	// Create tenant store and auth middleware
	var authMiddleware *auth.AuthMiddleware
	if config.Auth.Enabled {
		tenantStore := auth.NewInMemoryTenantStore()

		// Create default tenant for development/testing
		if _, _, err := tenantStore.CreateDefaultTenant(); err != nil {
			slogger.Error("Failed to create default tenant", "error", err)
		}

		authMiddleware = auth.NewAuthMiddleware(auth.AuthMiddlewareConfig{
			HMACSecretKey: config.Auth.HMACSecretKey,
			JWTSecretKey:  config.Auth.JWTSecretKey,
			TenantStore:   tenantStore,
			Logger:        &slogAdapter{slogger},
		})
	}

	server := &Server{
		router:          router.NewRouter(slogger),
		streamManager:   streaming.NewStreamManager(config.StreamConfig),
		authMiddleware:  authMiddleware,
		logger:          logger,
		slogger:         slogger,
		config:          config,
		configLoaded:    true, // Will be false until actual config loading is implemented
		shutdownTimeout: config.ShutdownTimeout,
	}

	// Create HTTP server
	mux := server.setupRoutes()
	server.httpServer = &http.Server{
		Addr:         ":" + config.Port,
		Handler:      mux,
		ReadTimeout:  config.ReadTimeout,
		WriteTimeout: config.WriteTimeout,
		IdleTimeout:  config.IdleTimeout,
	}

	return server
}

// setupRoutes configures the HTTP routes with middleware chain
func (s *Server) setupRoutes() http.Handler {
	mux := http.NewServeMux()

	// Health check endpoints (no middleware needed)
	mux.HandleFunc("/live", s.handleLiveness)
	mux.HandleFunc("/ready", s.handleReadiness)

	// API endpoints with full middleware chain
	if s.authMiddleware != nil {
		mux.HandleFunc("/v1/chat", s.corsMiddleware(s.authMiddleware.Authenticate(s.handleChat)))
		mux.HandleFunc("/v1/stream", s.corsMiddleware(s.authMiddleware.StreamMiddleware(s.authMiddleware.Authenticate(s.handleStream))))
	} else {
		// No authentication - for development only
		mux.HandleFunc("/v1/chat", s.corsMiddleware(s.handleChat))
		mux.HandleFunc("/v1/stream", s.corsMiddleware(s.handleStream))
	}

	// Metrics endpoint (will be implemented in later tasks)
	mux.HandleFunc("/metrics", s.handleMetrics)

	// Apply middleware chain to all routes
	handler := middleware.Chain(
		middleware.SecurityHeadersMiddleware,
		middleware.RequestIDMiddleware,
		middleware.LoggingMiddleware(s.logger),
		middleware.ErrorHandlingMiddleware(s.logger),
		middleware.TimeoutMiddleware(s.config.ReadTimeout),
		middleware.RateLimitMiddleware, // Placeholder for now
	)(mux)

	return handler
}

// Start starts the HTTP server
func (s *Server) Start(ctx context.Context) error {
	s.logger.Info("Starting gateway server",
		"port", s.config.Port,
		"read_timeout", s.config.ReadTimeout,
		"write_timeout", s.config.WriteTimeout,
		"idle_timeout", s.config.IdleTimeout,
		"auth_enabled", s.config.Auth.Enabled,
		"cors_enabled", s.config.CORS.Enabled,
	)

	// Start server in a goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- fmt.Errorf("server failed to start: %w", err)
		}
	}()

	// Wait for context cancellation or server error
	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		return s.Shutdown()
	}
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown() error {
	s.logger.Info("Shutting down gateway server", "timeout", s.shutdownTimeout)

	// Create shutdown context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()

	// Shutdown HTTP server
	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.logger.Error("Error during server shutdown", "error", err)
		return err
	}

	// Close stream manager
	if err := s.streamManager.Close(); err != nil {
		s.logger.Error("Error closing stream manager", "error", err)
		return err
	}

	// Close auth middleware
	if s.authMiddleware != nil {
		s.authMiddleware.Close()
	}

	s.logger.Info("Gateway server shutdown complete")
	return nil
}

// handleLiveness handles the /live endpoint (always returns 200)
func (s *Server) handleLiveness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "alive",
		"timestamp": time.Now().UTC(),
	})
}

// handleReadiness handles the /ready endpoint (returns 200 when config is loaded)
func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if !s.configLoaded {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "not_ready",
			"reason":    "configuration not loaded",
			"timestamp": time.Now().UTC(),
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ready",
		"timestamp": time.Now().UTC(),
	})
}

// handleChat handles the /v1/chat endpoint (non-streaming)
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, types.NewAPIError(types.ErrInvalidParams, "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}

	start := time.Now()

	// Parse request
	var req types.ChatRequest
	if err := s.parseJSONRequest(r, &req); err != nil {
		s.writeError(w, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("Invalid request: %v", err)), http.StatusBadRequest)
		return
	}

	// Ensure non-streaming
	req.Stream = false

	// Use request ID from middleware or generate one
	if requestID := middleware.GetRequestID(r.Context()); requestID != "" && req.Metadata.RequestID == "" {
		req.Metadata.RequestID = requestID
	} else if req.Metadata.RequestID == "" {
		req.Metadata.RequestID = s.generateRequestID()
	}

	// Get auth context if available
	var tenantID string
	if authCtx, ok := auth.GetAuthContext(r); ok {
		tenantID = authCtx.TenantID
		req.Metadata.TenantID = tenantID
	}

	// Log the incoming request
	s.logger.LogRequest(r.Context(), &req, tenantID)

	// Route the request
	decision, err := s.router.RouteRequest(r.Context(), req)
	if err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "stage", "routing")
		s.writeAPIError(w, err)
		return
	}

	// Log routing decision
	s.logger.LogRouteDecision(r.Context(), req.Metadata.RequestID, decision.Provider, decision.Model, decision.Reason)

	// Get the provider
	provider, exists := s.router.GetProvider(decision.Provider)
	if !exists {
		err := types.NewAPIError(types.ErrProviderUnavailable, "Provider not available")
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "provider", decision.Provider)
		s.writeError(w, err, http.StatusServiceUnavailable)
		return
	}

	// Execute the request
	response, err := provider.Chat(r.Context(), req)
	if err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "provider", decision.Provider, "stage", "execution")
		s.writeAPIError(w, err)
		return
	}

	// Calculate processing time
	duration := time.Since(start)
	response.Metadata.ProcessingTime = duration

	// Log successful response
	s.logger.LogResponse(r.Context(), response, duration)

	// Write successful response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "stage", "response_encoding")
	}
}

// handleStream handles the /v1/stream endpoint (SSE streaming)
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, types.NewAPIError(types.ErrInvalidParams, "Method not allowed"), http.StatusMethodNotAllowed)
		return
	}

	start := time.Now()

	// Parse request
	var req types.ChatRequest
	if err := s.parseJSONRequest(r, &req); err != nil {
		s.writeError(w, types.NewAPIError(types.ErrInvalidParams, fmt.Sprintf("Invalid request: %v", err)), http.StatusBadRequest)
		return
	}

	// Ensure streaming
	req.Stream = true

	// Use request ID from middleware or generate one
	if requestID := middleware.GetRequestID(r.Context()); requestID != "" && req.Metadata.RequestID == "" {
		req.Metadata.RequestID = requestID
	} else if req.Metadata.RequestID == "" {
		req.Metadata.RequestID = s.generateRequestID()
	}

	// Get auth context if available
	var tenantID string
	if authCtx, ok := auth.GetAuthContext(r); ok {
		tenantID = authCtx.TenantID
		req.Metadata.TenantID = tenantID
	}

	// Log the streaming request start
	s.logger.LogStreamStart(r.Context(), &req, tenantID)

	// Route the request
	decision, err := s.router.RouteRequest(r.Context(), req)
	if err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "stage", "routing")
		s.writeStreamError(w, req.Metadata.RequestID, err)
		return
	}

	// Log routing decision
	s.logger.LogRouteDecision(r.Context(), req.Metadata.RequestID, decision.Provider, decision.Model, decision.Reason)

	// Get the provider
	provider, exists := s.router.GetProvider(decision.Provider)
	if !exists {
		err := types.NewAPIError(types.ErrProviderUnavailable, "Provider not available")
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "provider", decision.Provider)
		s.writeStreamError(w, req.Metadata.RequestID, err)
		return
	}

	// Create SSE writer
	sseWriter := streaming.NewSSEWriter(w)
	defer sseWriter.Close()

	// Execute streaming request
	providerStream, err := provider.Stream(r.Context(), req)
	if err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "provider", decision.Provider, "stage", "stream_start")
		s.writeStreamErrorToSSE(sseWriter, req.Metadata.RequestID, err)
		return
	}
	defer providerStream.Close()

	// Create adapter to bridge provider.Stream to streaming.Stream
	streamAdapter := &providerStreamAdapter{
		providerStream: providerStream,
		ctx:            r.Context(),
		requestID:      req.Metadata.RequestID,
	}
	defer streamAdapter.Close()

	// Track final usage and cost for logging
	var finalUsage *types.Usage
	var finalCost *types.Cost

	// Create a wrapper to capture final events
	eventChan := make(chan types.StreamEvent, 1)
	go func() {
		defer close(eventChan)
		for event := range streamAdapter.Events() {
			if event.Type == types.EventTypeDone {
				if doneEvent, ok := event.Data.(types.DoneEvent); ok {
					finalUsage = &doneEvent.Usage
					finalCost = &doneEvent.Cost
				}
			}
			eventChan <- event
		}
	}()

	// Create new adapter with wrapped channel
	wrappedAdapter := &wrappedStreamAdapter{
		events:    eventChan,
		ctx:       r.Context(),
		requestID: req.Metadata.RequestID,
	}

	// Stream events to SSE
	if err := streaming.StreamToSSE(r.Context(), wrappedAdapter, sseWriter, s.config.HeartbeatInterval); err != nil {
		s.logger.LogError(r.Context(), err, req.Metadata.RequestID, "stage", "sse_streaming")
	}

	// Log stream completion
	duration := time.Since(start)
	s.logger.LogStreamEnd(r.Context(), req.Metadata.RequestID, finalUsage, finalCost, duration)
}

// handleMetrics handles the /metrics endpoint (placeholder for now)
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// TODO: Implement Prometheus metrics in task 10.1
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("# Metrics endpoint - implementation pending\n"))
}

// corsMiddleware adds CORS headers if enabled with proper allowlist validation
func (s *Server) corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.config.CORS.Enabled {
			origin := r.Header.Get("Origin")

			// Validate origin against allowlist
			if len(s.config.CORS.AllowOrigins) > 0 {
				originAllowed := false
				for _, allowedOrigin := range s.config.CORS.AllowOrigins {
					if allowedOrigin == "*" {
						// Wildcard allowed (not recommended for production)
						w.Header().Set("Access-Control-Allow-Origin", "*")
						originAllowed = true
						break
					} else if origin == allowedOrigin {
						// Exact match
						w.Header().Set("Access-Control-Allow-Origin", origin)
						originAllowed = true
						break
					}
				}

				// If origin not allowed, don't set CORS headers
				if !originAllowed && origin != "" {
					s.logger.Warn("CORS request from disallowed origin",
						"origin", origin,
						"allowed_origins", s.config.CORS.AllowOrigins,
						"request_id", middleware.GetRequestID(r.Context()))
					// Continue without CORS headers - browser will block
				}
			}

			// Set other CORS headers
			if len(s.config.CORS.AllowHeaders) > 0 {
				w.Header().Set("Access-Control-Allow-Headers", joinStrings(s.config.CORS.AllowHeaders, ", "))
			}

			if len(s.config.CORS.AllowMethods) > 0 {
				w.Header().Set("Access-Control-Allow-Methods", joinStrings(s.config.CORS.AllowMethods, ", "))
			}

			// Set additional CORS headers for browser compatibility
			if s.config.CORS.AllowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if s.config.CORS.MaxAge > 0 {
				w.Header().Set("Access-Control-Max-Age", fmt.Sprintf("%d", s.config.CORS.MaxAge))
			}

			// Handle preflight requests
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
		}

		next(w, r)
	}
}

// parseJSONRequest parses a JSON request body with size limits
func (s *Server) parseJSONRequest(r *http.Request, v interface{}) error {
	// Limit request body size
	r.Body = http.MaxBytesReader(nil, r.Body, s.config.MaxRequestSize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields() // Strict parsing

	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}

	return nil
}

// writeError writes an error response
func (s *Server) writeError(w http.ResponseWriter, apiErr *types.APIError, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(apiErr)
}

// writeAPIError writes an API error with appropriate status code
func (s *Server) writeAPIError(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*types.APIError); ok {
		statusCode := s.errorCodeToHTTPStatus(apiErr.Code)
		s.writeError(w, apiErr, statusCode)
	} else {
		// Generic error
		apiErr := types.NewAPIError(types.ErrProviderUnavailable, err.Error())
		s.writeError(w, apiErr, http.StatusInternalServerError)
	}
}

// writeStreamError writes an error for streaming endpoints
func (s *Server) writeStreamError(w http.ResponseWriter, requestID string, err error) {
	sseWriter := streaming.NewSSEWriter(w)
	defer sseWriter.Close()
	s.writeStreamErrorToSSE(sseWriter, requestID, err)
}

// writeStreamErrorToSSE writes an error event to SSE
func (s *Server) writeStreamErrorToSSE(sseWriter *streaming.SSEWriter, requestID string, err error) {
	var errorEvent types.ErrorEvent

	if apiErr, ok := err.(*types.APIError); ok {
		errorEvent = types.ErrorEvent{
			Code:    string(apiErr.Code),
			Message: apiErr.Message,
		}
	} else {
		errorEvent = types.ErrorEvent{
			Code:    string(types.ErrProviderUnavailable),
			Message: err.Error(),
		}
	}

	event := types.StreamEvent{
		Type:      types.EventTypeError,
		Data:      errorEvent,
		RequestID: requestID,
		Timestamp: time.Now(),
	}

	sseWriter.WriteEvent(event)
}

// errorCodeToHTTPStatus maps API error codes to HTTP status codes
func (s *Server) errorCodeToHTTPStatus(code types.ErrorCode) int {
	switch code {
	case types.ErrInvalidParams:
		return http.StatusBadRequest
	case types.ErrAuthFailed:
		return http.StatusUnauthorized
	case types.ErrPolicyViolation:
		return http.StatusForbidden
	case types.ErrTimeout:
		return http.StatusRequestTimeout
	case types.ErrRequestTooLarge:
		return http.StatusRequestEntityTooLarge
	case types.ErrRateLimited:
		return http.StatusTooManyRequests
	case types.ErrProviderUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// generateRequestID generates a unique request ID
func (s *Server) generateRequestID() string {
	return fmt.Sprintf("req_%d", time.Now().UnixNano())
}

// joinStrings joins a slice of strings with a separator
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	if len(strs) == 1 {
		return strs[0]
	}

	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}

// RunWithGracefulShutdown runs the server with graceful shutdown handling
func RunWithGracefulShutdown(server *Server, logger *slog.Logger) error {
	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- server.Start(ctx)
	}()

	// Wait for shutdown signal or server error
	select {
	case sig := <-sigChan:
		logger.Info("Received shutdown signal", "signal", sig)
		cancel() // This will trigger graceful shutdown
		return <-errChan
	case err := <-errChan:
		return err
	}
}

// providerStreamAdapter adapts provider.Stream to streaming.Stream
type providerStreamAdapter struct {
	providerStream provider.Stream
	ctx            context.Context
	requestID      string
}

// Events returns the events channel from the provider stream
func (a *providerStreamAdapter) Events() <-chan types.StreamEvent {
	return a.providerStream.Events()
}

// Close closes the provider stream
func (a *providerStreamAdapter) Close() error {
	return a.providerStream.Close()
}

// Context returns the adapter's context
func (a *providerStreamAdapter) Context() context.Context {
	return a.ctx
}

// RequestID returns the request ID
func (a *providerStreamAdapter) RequestID() string {
	return a.requestID
}

// wrappedStreamAdapter wraps a stream event channel
type wrappedStreamAdapter struct {
	events    <-chan types.StreamEvent
	ctx       context.Context
	requestID string
}

// Events returns the events channel
func (w *wrappedStreamAdapter) Events() <-chan types.StreamEvent {
	return w.events
}

// Close is a no-op for the wrapper
func (w *wrappedStreamAdapter) Close() error {
	return nil
}

// Context returns the adapter's context
func (w *wrappedStreamAdapter) Context() context.Context {
	return w.ctx
}

// RequestID returns the request ID
func (w *wrappedStreamAdapter) RequestID() string {
	return w.requestID
}

// slogAdapter adapts slog.Logger to auth.Logger interface
type slogAdapter struct {
	logger *slog.Logger
}

func (s *slogAdapter) Info(msg string, fields ...interface{}) {
	s.logger.Info(msg, fields...)
}

func (s *slogAdapter) Error(msg string, fields ...interface{}) {
	s.logger.Error(msg, fields...)
}

func (s *slogAdapter) Warn(msg string, fields ...interface{}) {
	s.logger.Warn(msg, fields...)
}
