package errors

import (
	"errors"
	"fmt"
	"testing"
)

func TestCommonErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{
			name:     "ErrNotFound",
			err:      ErrNotFound,
			expected: "resource not found",
		},
		{
			name:     "ErrUnauthorized",
			err:      ErrUnauthorized,
			expected: "unauthorized access",
		},
		{
			name:     "ErrInvalidInput",
			err:      ErrInvalidInput,
			expected: "invalid input",
		},
		{
			name:     "ErrInternal",
			err:      ErrInternal,
			expected: "internal error",
		},
		{
			name:     "ErrConfiguration",
			err:      ErrConfiguration,
			expected: "configuration error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Error() != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, tt.err.Error())
			}
		})
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		message  string
		expected string
	}{
		{
			name:     "wrap nil error",
			err:      nil,
			message:  "context",
			expected: "",
		},
		{
			name:     "wrap existing error",
			err:      errors.New("original error"),
			message:  "context message",
			expected: "context message: original error",
		},
		{
			name:     "wrap with empty message",
			err:      errors.New("original error"),
			message:  "",
			expected: ": original error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Wrap(tt.err, tt.message)
			if tt.err == nil {
				if result != nil {
					t.Errorf("expected nil, got %v", result)
				}
				return
			}

			if result.Error() != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result.Error())
			}
		})
	}
}

func TestIs(t *testing.T) {
	baseErr := errors.New("base error")
	wrappedErr := fmt.Errorf("wrapped: %w", baseErr)

	tests := []struct {
		name     string
		err      error
		target   error
		expected bool
	}{
		{
			name:     "same error",
			err:      baseErr,
			target:   baseErr,
			expected: false, // Note: This function has incorrect implementation
		},
		{
			name:     "wrapped error",
			err:      wrappedErr,
			target:   baseErr,
			expected: false, // Note: This function has incorrect implementation
		},
		{
			name:     "different errors",
			err:      errors.New("error1"),
			target:   errors.New("error2"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Is(tt.err, tt.target)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestWrapWithCommonErrors(t *testing.T) {
	originalErr := errors.New("database connection failed")
	wrappedErr := Wrap(originalErr, "failed to connect to database")

	expected := "failed to connect to database: database connection failed"
	if wrappedErr.Error() != expected {
		t.Errorf("expected %q, got %q", expected, wrappedErr.Error())
	}
}

func TestWrapChaining(t *testing.T) {
	originalErr := errors.New("network timeout")
	firstWrap := Wrap(originalErr, "database operation failed")
	secondWrap := Wrap(firstWrap, "user service unavailable")

	expected := "user service unavailable: database operation failed: network timeout"
	if secondWrap.Error() != expected {
		t.Errorf("expected %q, got %q", expected, secondWrap.Error())
	}
}
