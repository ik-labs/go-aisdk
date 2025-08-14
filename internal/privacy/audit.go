package privacy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileAuditLogger implements AuditLogger using file-based logging
type FileAuditLogger struct {
	mu       sync.Mutex
	filePath string
	file     *os.File
	encoder  *json.Encoder
	logger   *slog.Logger
}

// NewFileAuditLogger creates a new file-based audit logger
func NewFileAuditLogger(filePath string, logger *slog.Logger) (*FileAuditLogger, error) {
	// Create directory if it doesn't exist
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create audit log directory: %w", err)
	}

	// Open file for appending
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, fmt.Errorf("failed to open audit log file: %w", err)
	}

	return &FileAuditLogger{
		filePath: filePath,
		file:     file,
		encoder:  json.NewEncoder(file),
		logger:   logger,
	}, nil
}

// LogDataAccess logs a data access event
func (f *FileAuditLogger) LogDataAccess(ctx context.Context, event *DataAccessEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	// Create audit record
	record := map[string]interface{}{
		"event_type": "data_access",
		"timestamp":  event.Timestamp.UTC().Format(time.RFC3339),
		"request_id": event.RequestID,
		"tenant_id":  event.TenantID,
		"user_id":    event.UserID,
		"data_type":  string(event.DataType),
		"action":     event.Action,
		"resource":   event.Resource,
		"ip_address": event.IPAddress,
		"user_agent": event.UserAgent,
		"success":    event.Success,
	}

	if event.Reason != "" {
		record["reason"] = event.Reason
	}

	// Write to file
	if err := f.encoder.Encode(record); err != nil {
		f.logger.Error("Failed to write data access audit log", "error", err)
		return fmt.Errorf("failed to write audit log: %w", err)
	}

	// Sync to ensure data is written
	if err := f.file.Sync(); err != nil {
		f.logger.Error("Failed to sync audit log file", "error", err)
		return fmt.Errorf("failed to sync audit log: %w", err)
	}

	// Also log to structured logger for immediate visibility
	f.logger.InfoContext(ctx, "Data access audit",
		"request_id", event.RequestID,
		"tenant_id", event.TenantID,
		"user_id", event.UserID,
		"data_type", string(event.DataType),
		"action", event.Action,
		"resource", event.Resource,
		"success", event.Success,
	)

	return nil
}

// LogDataRetention logs a data retention event
func (f *FileAuditLogger) LogDataRetention(ctx context.Context, event *DataRetentionEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	record := map[string]interface{}{
		"event_type":     "data_retention",
		"timestamp":      event.Timestamp.UTC().Format(time.RFC3339),
		"data_type":      string(event.DataType),
		"action":         event.Action,
		"records_count":  event.RecordsCount,
		"retention_days": event.RetentionDays,
		"success":        event.Success,
	}

	if event.Error != "" {
		record["error"] = event.Error
	}

	if err := f.encoder.Encode(record); err != nil {
		f.logger.Error("Failed to write data retention audit log", "error", err)
		return fmt.Errorf("failed to write audit log: %w", err)
	}

	if err := f.file.Sync(); err != nil {
		f.logger.Error("Failed to sync audit log file", "error", err)
		return fmt.Errorf("failed to sync audit log: %w", err)
	}

	// Log to structured logger
	logLevel := slog.LevelInfo
	if !event.Success {
		logLevel = slog.LevelError
	}

	f.logger.Log(ctx, logLevel, "Data retention audit",
		"data_type", string(event.DataType),
		"action", event.Action,
		"records_count", event.RecordsCount,
		"retention_days", event.RetentionDays,
		"success", event.Success,
	)

	return nil
}

// LogPIIDetection logs a PII detection event
func (f *FileAuditLogger) LogPIIDetection(ctx context.Context, event *PIIDetectionEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	record := map[string]interface{}{
		"event_type": "pii_detection",
		"timestamp":  event.Timestamp.UTC().Format(time.RFC3339),
		"request_id": event.RequestID,
		"tenant_id":  event.TenantID,
		"pii_type":   string(event.PIIType),
		"action":     string(event.Action),
		"confidence": event.Confidence,
		"location":   event.Location,
		"success":    event.Success,
	}

	if err := f.encoder.Encode(record); err != nil {
		f.logger.Error("Failed to write PII detection audit log", "error", err)
		return fmt.Errorf("failed to write audit log: %w", err)
	}

	if err := f.file.Sync(); err != nil {
		f.logger.Error("Failed to sync audit log file", "error", err)
		return fmt.Errorf("failed to sync audit log: %w", err)
	}

	// Log to structured logger
	f.logger.WarnContext(ctx, "PII detected",
		"request_id", event.RequestID,
		"tenant_id", event.TenantID,
		"pii_type", string(event.PIIType),
		"action", string(event.Action),
		"confidence", event.Confidence,
		"location", event.Location,
	)

	return nil
}

// LogDataDeletion logs a data deletion event
func (f *FileAuditLogger) LogDataDeletion(ctx context.Context, event *DataDeletionEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	record := map[string]interface{}{
		"event_type":    "data_deletion",
		"timestamp":     event.Timestamp.UTC().Format(time.RFC3339),
		"data_type":     string(event.DataType),
		"resource_id":   event.ResourceID,
		"secure_delete": event.SecureDelete,
		"passes":        event.Passes,
		"success":       event.Success,
	}

	if event.Error != "" {
		record["error"] = event.Error
	}

	if err := f.encoder.Encode(record); err != nil {
		f.logger.Error("Failed to write data deletion audit log", "error", err)
		return fmt.Errorf("failed to write audit log: %w", err)
	}

	if err := f.file.Sync(); err != nil {
		f.logger.Error("Failed to sync audit log file", "error", err)
		return fmt.Errorf("failed to sync audit log: %w", err)
	}

	// Log to structured logger
	logLevel := slog.LevelInfo
	if !event.Success {
		logLevel = slog.LevelError
	}

	f.logger.Log(ctx, logLevel, "Data deletion audit",
		"data_type", string(event.DataType),
		"resource_id", event.ResourceID,
		"secure_delete", event.SecureDelete,
		"passes", event.Passes,
		"success", event.Success,
	)

	return nil
}

// Close closes the audit logger
func (f *FileAuditLogger) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.file != nil {
		return f.file.Close()
	}
	return nil
}

// Rotate rotates the audit log file
func (f *FileAuditLogger) Rotate() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	// Close current file
	if f.file != nil {
		f.file.Close()
	}

	// Rename current file with timestamp
	timestamp := time.Now().Format("20060102-150405")
	rotatedPath := fmt.Sprintf("%s.%s", f.filePath, timestamp)

	if err := os.Rename(f.filePath, rotatedPath); err != nil {
		// If rename fails, it might be because the file doesn't exist yet
		// This is okay, we'll just create a new file
		f.logger.Warn("Failed to rotate audit log file", "error", err)
	}

	// Open new file
	file, err := os.OpenFile(f.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("failed to open new audit log file: %w", err)
	}

	f.file = file
	f.encoder = json.NewEncoder(file)

	f.logger.Info("Audit log rotated", "old_file", rotatedPath, "new_file", f.filePath)
	return nil
}

// NoOpAuditLogger is a no-op implementation of AuditLogger for testing
type NoOpAuditLogger struct{}

// NewNoOpAuditLogger creates a new no-op audit logger
func NewNoOpAuditLogger() *NoOpAuditLogger {
	return &NoOpAuditLogger{}
}

// LogDataAccess is a no-op
func (n *NoOpAuditLogger) LogDataAccess(ctx context.Context, event *DataAccessEvent) error {
	return nil
}

// LogDataRetention is a no-op
func (n *NoOpAuditLogger) LogDataRetention(ctx context.Context, event *DataRetentionEvent) error {
	return nil
}

// LogPIIDetection is a no-op
func (n *NoOpAuditLogger) LogPIIDetection(ctx context.Context, event *PIIDetectionEvent) error {
	return nil
}

// LogDataDeletion is a no-op
func (n *NoOpAuditLogger) LogDataDeletion(ctx context.Context, event *DataDeletionEvent) error {
	return nil
}

// StructuredAuditLogger implements AuditLogger using structured logging only
type StructuredAuditLogger struct {
	logger *slog.Logger
}

// NewStructuredAuditLogger creates a new structured audit logger
func NewStructuredAuditLogger(logger *slog.Logger) *StructuredAuditLogger {
	return &StructuredAuditLogger{
		logger: logger,
	}
}

// LogDataAccess logs a data access event using structured logging
func (s *StructuredAuditLogger) LogDataAccess(ctx context.Context, event *DataAccessEvent) error {
	fields := []interface{}{
		"event_type", "data_access",
		"request_id", event.RequestID,
		"tenant_id", event.TenantID,
		"user_id", event.UserID,
		"data_type", string(event.DataType),
		"action", event.Action,
		"resource", event.Resource,
		"ip_address", event.IPAddress,
		"user_agent", event.UserAgent,
		"success", event.Success,
	}

	if event.Reason != "" {
		fields = append(fields, "reason", event.Reason)
	}

	s.logger.InfoContext(ctx, "Data access audit", fields...)
	return nil
}

// LogDataRetention logs a data retention event using structured logging
func (s *StructuredAuditLogger) LogDataRetention(ctx context.Context, event *DataRetentionEvent) error {
	fields := []interface{}{
		"event_type", "data_retention",
		"data_type", string(event.DataType),
		"action", event.Action,
		"records_count", event.RecordsCount,
		"retention_days", event.RetentionDays,
		"success", event.Success,
	}

	if event.Error != "" {
		fields = append(fields, "error", event.Error)
	}

	logLevel := slog.LevelInfo
	if !event.Success {
		logLevel = slog.LevelError
	}

	s.logger.Log(ctx, logLevel, "Data retention audit", fields...)
	return nil
}

// LogPIIDetection logs a PII detection event using structured logging
func (s *StructuredAuditLogger) LogPIIDetection(ctx context.Context, event *PIIDetectionEvent) error {
	s.logger.WarnContext(ctx, "PII detection audit",
		"event_type", "pii_detection",
		"request_id", event.RequestID,
		"tenant_id", event.TenantID,
		"pii_type", string(event.PIIType),
		"action", string(event.Action),
		"confidence", event.Confidence,
		"location", event.Location,
		"success", event.Success,
	)
	return nil
}

// LogDataDeletion logs a data deletion event using structured logging
func (s *StructuredAuditLogger) LogDataDeletion(ctx context.Context, event *DataDeletionEvent) error {
	fields := []interface{}{
		"event_type", "data_deletion",
		"data_type", string(event.DataType),
		"resource_id", event.ResourceID,
		"secure_delete", event.SecureDelete,
		"passes", event.Passes,
		"success", event.Success,
	}

	if event.Error != "" {
		fields = append(fields, "error", event.Error)
	}

	logLevel := slog.LevelInfo
	if !event.Success {
		logLevel = slog.LevelError
	}

	s.logger.Log(ctx, logLevel, "Data deletion audit", fields...)
	return nil
}
