package env

// Moved from pkg/utils/env.go to a dedicated env package
// This improves organization and makes environment-related functionality more discoverable

import (
	"os"
	"strconv"
)

// Get retrieves an environment variable with a default value
func Get(key, defaultValue string) string {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue
	}
	return value
}

// GetBool retrieves a boolean environment variable with a default value
func GetBool(key string, defaultValue bool) bool {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue
	}

	boolValue, err := strconv.ParseBool(value)
	if err != nil {
		return defaultValue
	}

	return boolValue
}

// GetInt retrieves an integer environment variable with a default value
func GetInt(key string, defaultValue int) int {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue
	}

	intValue, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue
	}

	return intValue
}
