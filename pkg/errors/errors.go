package errors

import (
	"errors"
	"fmt"
)

// Common error types
var (
	ErrNotFound      = fmt.Errorf("resource not found")
	ErrUnauthorized  = fmt.Errorf("unauthorized access")
	ErrInvalidInput  = fmt.Errorf("invalid input")
	ErrInternal      = fmt.Errorf("internal error")
	ErrConfiguration = fmt.Errorf("configuration error")
	ErrAPICall       = fmt.Errorf("api call failed")
	ErrBuildFailed   = fmt.Errorf("build process failed")
	ErrDaemonError   = fmt.Errorf("daemon error")
)

// AppError represents an application-level error with context
type AppError struct {
	Code    string
	Message string
	Err     error
	Context map[string]interface{}
}

// Error implements the error interface
func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap returns the wrapped error
func (e *AppError) Unwrap() error {
	return e.Err
}

// WithContext adds context information to the error
func (e *AppError) WithContext(key string, value interface{}) *AppError {
	if e.Context == nil {
		e.Context = make(map[string]interface{})
	}
	e.Context[key] = value
	return e
}

// New creates a new application error
func New(code, message string, err error) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Err:     err,
		Context: make(map[string]interface{}),
	}
}

// Wrap adds context to an error using errors.Join pattern
func Wrap(err error, message string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", message, err)
}

// Is checks if an error matches a target (uses errors.Is)
func Is(err, target error) bool {
	return errors.Is(err, target)
}

// As unwraps an error to a specific type
func As(err error, target interface{}) bool {
	return errors.As(err, target)
}
