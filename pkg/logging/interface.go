package logging

import (
	"context"
)

// LoggerInterface defines the contract for logging operations
// This allows for easy mocking and alternative implementations
type LoggerInterface interface {
	// Log level setters
	SetLevel(levelStr string)

	// Structured logging methods
	Debug(msg string, fields ...Field)
	Info(msg string, fields ...Field)
	Warn(msg string, fields ...Field)
	Error(msg string, fields ...Field)
	Fatal(msg string, fields ...Field)

	// Methods with context
	DebugContext(ctx context.Context, msg string, fields ...Field)
	InfoContext(ctx context.Context, msg string, fields ...Field)
	WarnContext(ctx context.Context, msg string, fields ...Field)
	ErrorContext(ctx context.Context, msg string, fields ...Field)

	// With context returns a new logger with context
	WithContext(ctx context.Context) LoggerInterface

	// With fields returns a new logger with additional fields
	WithFields(fields ...Field) LoggerInterface

	// Close flushes any buffered logs
	Close() error
}

// Field represents a structured log field
type Field struct {
	Key   string
	Value interface{}
}

// NewField creates a new log field
func NewField(key string, value interface{}) Field {
	return Field{Key: key, Value: value}
}
