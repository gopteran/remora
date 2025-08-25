package env

import (
	"os"
	"testing"
)

func TestGet(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		envValue     string
		defaultValue string
		setEnv       bool
		expected     string
	}{
		{
			name:         "environment variable exists",
			key:          "TEST_VAR",
			envValue:     "test_value",
			defaultValue: "default",
			setEnv:       true,
			expected:     "test_value",
		},
		{
			name:         "environment variable does not exist",
			key:          "NON_EXISTENT_VAR",
			envValue:     "",
			defaultValue: "default_value",
			setEnv:       false,
			expected:     "default_value",
		},
		{
			name:         "empty environment variable",
			key:          "EMPTY_VAR",
			envValue:     "",
			defaultValue: "default",
			setEnv:       true,
			expected:     "",
		},
		{
			name:         "empty default value",
			key:          "MISSING_VAR",
			envValue:     "",
			defaultValue: "",
			setEnv:       false,
			expected:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clean up environment
			defer os.Unsetenv(tt.key)

			if tt.setEnv {
				os.Setenv(tt.key, tt.envValue)
			}

			result := Get(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestGetBool(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		envValue     string
		defaultValue bool
		setEnv       bool
		expected     bool
	}{
		{
			name:         "true string",
			key:          "BOOL_VAR",
			envValue:     "true",
			defaultValue: false,
			setEnv:       true,
			expected:     true,
		},
		{
			name:         "false string",
			key:          "BOOL_VAR",
			envValue:     "false",
			defaultValue: true,
			setEnv:       true,
			expected:     false,
		},
		{
			name:         "1 string",
			key:          "BOOL_VAR",
			envValue:     "1",
			defaultValue: false,
			setEnv:       true,
			expected:     true,
		},
		{
			name:         "0 string",
			key:          "BOOL_VAR",
			envValue:     "0",
			defaultValue: true,
			setEnv:       true,
			expected:     false,
		},
		{
			name:         "invalid boolean string",
			key:          "BOOL_VAR",
			envValue:     "invalid",
			defaultValue: true,
			setEnv:       true,
			expected:     true, // should return default
		},
		{
			name:         "environment variable does not exist",
			key:          "NON_EXISTENT_BOOL",
			envValue:     "",
			defaultValue: false,
			setEnv:       false,
			expected:     false,
		},
		{
			name:         "empty string",
			key:          "EMPTY_BOOL",
			envValue:     "",
			defaultValue: true,
			setEnv:       true,
			expected:     true, // should return default for invalid empty string
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clean up environment
			defer os.Unsetenv(tt.key)

			if tt.setEnv {
				os.Setenv(tt.key, tt.envValue)
			}

			result := GetBool(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestGetInt(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		envValue     string
		defaultValue int
		setEnv       bool
		expected     int
	}{
		{
			name:         "valid positive integer",
			key:          "INT_VAR",
			envValue:     "42",
			defaultValue: 0,
			setEnv:       true,
			expected:     42,
		},
		{
			name:         "valid negative integer",
			key:          "INT_VAR",
			envValue:     "-123",
			defaultValue: 0,
			setEnv:       true,
			expected:     -123,
		},
		{
			name:         "zero",
			key:          "INT_VAR",
			envValue:     "0",
			defaultValue: 100,
			setEnv:       true,
			expected:     0,
		},
		{
			name:         "invalid integer string",
			key:          "INT_VAR",
			envValue:     "not_a_number",
			defaultValue: 50,
			setEnv:       true,
			expected:     50, // should return default
		},
		{
			name:         "floating point number",
			key:          "INT_VAR",
			envValue:     "3.14",
			defaultValue: 10,
			setEnv:       true,
			expected:     10, // should return default for invalid format
		},
		{
			name:         "environment variable does not exist",
			key:          "NON_EXISTENT_INT",
			envValue:     "",
			defaultValue: 25,
			setEnv:       false,
			expected:     25,
		},
		{
			name:         "empty string",
			key:          "EMPTY_INT",
			envValue:     "",
			defaultValue: 75,
			setEnv:       true,
			expected:     75, // should return default for empty string
		},
		{
			name:         "large number",
			key:          "LARGE_INT",
			envValue:     "2147483647", // max int32
			defaultValue: 0,
			setEnv:       true,
			expected:     2147483647,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clean up environment
			defer os.Unsetenv(tt.key)

			if tt.setEnv {
				os.Setenv(tt.key, tt.envValue)
			}

			result := GetInt(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestEnvironmentIsolation(t *testing.T) {
	// Test that setting environment variables doesn't affect other tests
	key := "ISOLATION_TEST"

	// Ensure the variable is not set initially
	_, exists := os.LookupEnv(key)
	if exists {
		os.Unsetenv(key)
	}

	// Test 1: Variable should not exist
	result1 := Get(key, "default1")
	if result1 != "default1" {
		t.Errorf("expected 'default1', got %q", result1)
	}

	// Test 2: Set the variable and test
	os.Setenv(key, "test_value")
	result2 := Get(key, "default2")
	if result2 != "test_value" {
		t.Errorf("expected 'test_value', got %q", result2)
	}

	// Clean up
	os.Unsetenv(key)

	// Test 3: Variable should not exist again
	result3 := Get(key, "default3")
	if result3 != "default3" {
		t.Errorf("expected 'default3', got %q", result3)
	}
}
