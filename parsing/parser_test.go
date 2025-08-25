package parsing

import (
	"errors"
	"strings"
	"testing"
)

func TestParseJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		target   interface{}
		expected interface{}
		wantErr  bool
	}{
		{
			name:     "parse simple object",
			input:    `{"name": "test", "value": 123}`,
			target:   &map[string]interface{}{},
			expected: map[string]interface{}{"name": "test", "value": float64(123)},
			wantErr:  false,
		},
		{
			name:     "parse array",
			input:    `[1, 2, 3]`,
			target:   &[]int{},
			expected: []int{1, 2, 3},
			wantErr:  false,
		},
		{
			name:     "parse string",
			input:    `"hello world"`,
			target:   new(string),
			expected: "hello world",
			wantErr:  false,
		},
		{
			name:     "invalid JSON",
			input:    `{invalid json}`,
			target:   &map[string]interface{}{},
			expected: nil,
			wantErr:  true,
		},
		{
			name:     "empty JSON object",
			input:    `{}`,
			target:   &map[string]interface{}{},
			expected: map[string]interface{}{},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := strings.NewReader(tt.input)
			err := ParseJSON(reader, tt.target)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			// Dereference pointers for comparison
			var actual interface{}
			switch v := tt.target.(type) {
			case *map[string]interface{}:
				actual = *v
			case *[]int:
				actual = *v
			case *string:
				actual = *v
			default:
				t.Fatalf("unsupported target type: %T", tt.target)
			}

			// Special handling for map comparison
			if expectedMap, ok := tt.expected.(map[string]interface{}); ok {
				actualMap, ok := actual.(map[string]interface{})
				if !ok {
					t.Errorf("expected map[string]interface{}, got %T", actual)
					return
				}
				if len(actualMap) != len(expectedMap) {
					t.Errorf("expected map length %d, got %d", len(expectedMap), len(actualMap))
					return
				}
				for k, v := range expectedMap {
					if actualMap[k] != v {
						t.Errorf("expected %v for key %q, got %v", v, k, actualMap[k])
					}
				}
			} else if expectedSlice, ok := tt.expected.([]int); ok {
				actualSlice, ok := actual.([]int)
				if !ok {
					t.Errorf("expected []int, got %T", actual)
					return
				}
				if len(actualSlice) != len(expectedSlice) {
					t.Errorf("expected slice length %d, got %d", len(expectedSlice), len(actualSlice))
					return
				}
				for i, v := range expectedSlice {
					if actualSlice[i] != v {
						t.Errorf("expected %v at index %d, got %v", v, i, actualSlice[i])
					}
				}
			} else {
				if actual != tt.expected {
					t.Errorf("expected %v, got %v", tt.expected, actual)
				}
			}
		})
	}
}

func TestParseJSONWithStruct(t *testing.T) {
	type Person struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	input := `{"name": "John Doe", "age": 30}`
	reader := strings.NewReader(input)
	var person Person

	err := ParseJSON(reader, &person)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}

	if person.Name != "John Doe" {
		t.Errorf("expected name 'John Doe', got %q", person.Name)
	}

	if person.Age != 30 {
		t.Errorf("expected age 30, got %d", person.Age)
	}
}

func TestParseJSONWithInvalidReader(t *testing.T) {
	// Test with a failing reader
	reader := &failingReader{}
	var target map[string]interface{}

	err := ParseJSON(reader, &target)
	if err == nil {
		t.Error("expected error when reader fails, got nil")
	}

	if !strings.Contains(err.Error(), "failed to read data") {
		t.Errorf("expected error to contain 'failed to read data', got %q", err.Error())
	}
}

func TestParseString(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		separator string
		expected  []string
	}{
		{
			name:      "comma separated",
			input:     "apple,banana,cherry",
			separator: ",",
			expected:  []string{"apple", "banana", "cherry"},
		},
		{
			name:      "space separated",
			input:     "one two three",
			separator: " ",
			expected:  []string{"one", "two", "three"},
		},
		{
			name:      "pipe separated",
			input:     "alpha|beta|gamma",
			separator: "|",
			expected:  []string{"alpha", "beta", "gamma"},
		},
		{
			name:      "single item",
			input:     "single",
			separator: ",",
			expected:  []string{"single"},
		},
		{
			name:      "empty string",
			input:     "",
			separator: ",",
			expected:  []string{},
		},
		{
			name:      "empty parts",
			input:     "a,,b",
			separator: ",",
			expected:  []string{"a", "", "b"},
		},
		{
			name:      "separator at end",
			input:     "a,b,",
			separator: ",",
			expected:  []string{"a", "b", ""},
		},
		{
			name:      "separator at beginning",
			input:     ",a,b",
			separator: ",",
			expected:  []string{"", "a", "b"},
		},
		{
			name:      "no separator found",
			input:     "noseparator",
			separator: ",",
			expected:  []string{"noseparator"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseString(tt.input, tt.separator)

			if len(result) != len(tt.expected) {
				t.Errorf("expected length %d, got %d", len(tt.expected), len(result))
				return
			}

			for i, expected := range tt.expected {
				if result[i] != expected {
					t.Errorf("expected %q at index %d, got %q", expected, i, result[i])
				}
			}
		})
	}
}

func TestParseStringEdgeCases(t *testing.T) {
	// Test with multi-character separator
	result := ParseString("hello::world::test", "::")
	expected := []string{"hello", "world", "test"}

	if len(result) != len(expected) {
		t.Errorf("expected length %d, got %d", len(expected), len(result))
		return
	}

	for i, exp := range expected {
		if result[i] != exp {
			t.Errorf("expected %q at index %d, got %q", exp, i, result[i])
		}
	}

	// Test with newline separator
	result2 := ParseString("line1\nline2\nline3", "\n")
	expected2 := []string{"line1", "line2", "line3"}

	if len(result2) != len(expected2) {
		t.Errorf("expected length %d, got %d", len(expected2), len(result2))
		return
	}

	for i, exp := range expected2 {
		if result2[i] != exp {
			t.Errorf("expected %q at index %d, got %q", exp, i, result2[i])
		}
	}
}

// failingReader is a test helper that always returns an error when Read is called
type failingReader struct{}

func (f *failingReader) Read(p []byte) (n int, err error) {
	return 0, errors.New("read failed")
}
