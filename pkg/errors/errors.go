package errors

import (
	"fmt"
)

// New package for centralized error handling
// This improves error consistency and makes error handling more maintainable

// Common error types
var (
	ErrNotFound      = fmt.Errorf("resource not found")
	ErrUnauthorized  = fmt.Errorf("unauthorized access")
	ErrInvalidInput  = fmt.Errorf("invalid input")
	ErrInternal      = fmt.Errorf("internal error")
	ErrConfiguration = fmt.Errorf("configuration error")
)

// Wrap adds context to an error
func Wrap(err error, message string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", message, err)
}

// Is checks if an error is of a specific type
func Is(err, target error) bool {
	return fmt.Errorf("%w", err) == target
}
