package parsing

// Moved from pkg/utils/parse.go to a dedicated parsing package
// This improves organization and makes parsing functionality more discoverable

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// ParseJSON parses JSON data from a reader into a target interface
func ParseJSON(reader io.Reader, target interface{}) error {
	data, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("failed to read data: %w", err)
	}

	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}

	return nil
}

// ParseString parses a string into a specific format
func ParseString(input string, separator string) []string {
	if input == "" {
		return []string{}
	}

	return strings.Split(input, separator)
}
