package utils

import (
	"testing"
)

func TestParseJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		target   interface{}
		expected interface{}
		wantErr  bool
	}{
		{
			name:     "parse simple object",
			input:    []byte(`{"name": "test", "value": 123}`),
			target:   &map[string]interface{}{},
			expected: map[string]interface{}{"name": "test", "value": float64(123)},
			wantErr:  false,
		},
		{
			name:     "parse array",
			input:    []byte(`[1, 2, 3]`),
			target:   &[]int{},
			expected: []int{1, 2, 3},
			wantErr:  false,
		},
		{
			name:     "parse string",
			input:    []byte(`"hello world"`),
			target:   new(string),
			expected: "hello world",
			wantErr:  false,
		},
		{
			name:     "parse number",
			input:    []byte(`42`),
			target:   new(int),
			expected: 42,
			wantErr:  false,
		},
		{
			name:     "parse boolean",
			input:    []byte(`true`),
			target:   new(bool),
			expected: true,
			wantErr:  false,
		},
		{
			name:     "invalid JSON",
			input:    []byte(`{invalid json}`),
			target:   &map[string]interface{}{},
			expected: nil,
			wantErr:  true,
		},
		{
			name:     "empty JSON object",
			input:    []byte(`{}`),
			target:   &map[string]interface{}{},
			expected: map[string]interface{}{},
			wantErr:  false,
		},
		{
			name:     "null value",
			input:    []byte(`null`),
			target:   new(interface{}),
			expected: nil,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ParseJSON(tt.input, tt.target)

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
			case *int:
				actual = *v
			case *bool:
				actual = *v
			case *interface{}:
				actual = *v
			default:
				t.Fatalf("unsupported target type: %T", tt.target)
			}

			// Special handling for different types
			switch expected := tt.expected.(type) {
			case map[string]interface{}:
				actualMap, ok := actual.(map[string]interface{})
				if !ok {
					t.Errorf("expected map[string]interface{}, got %T", actual)
					return
				}
				if len(actualMap) != len(expected) {
					t.Errorf("expected map length %d, got %d", len(expected), len(actualMap))
					return
				}
				for k, v := range expected {
					if actualMap[k] != v {
						t.Errorf("expected %v for key %q, got %v", v, k, actualMap[k])
					}
				}
			case []int:
				actualSlice, ok := actual.([]int)
				if !ok {
					t.Errorf("expected []int, got %T", actual)
					return
				}
				if len(actualSlice) != len(expected) {
					t.Errorf("expected slice length %d, got %d", len(expected), len(actualSlice))
					return
				}
				for i, v := range expected {
					if actualSlice[i] != v {
						t.Errorf("expected %v at index %d, got %v", v, i, actualSlice[i])
					}
				}
			default:
				if actual != expected {
					t.Errorf("expected %v, got %v", expected, actual)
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

	input := []byte(`{"name": "John Doe", "age": 30}`)
	var person Person

	err := ParseJSON(input, &person)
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

func TestParseJSONWithNestedStruct(t *testing.T) {
	type Address struct {
		Street string `json:"street"`
		City   string `json:"city"`
	}

	type Person struct {
		Name    string  `json:"name"`
		Address Address `json:"address"`
	}

	input := []byte(`{
		"name": "Jane Doe",
		"address": {
			"street": "123 Main St",
			"city": "Anytown"
		}
	}`)

	var person Person
	err := ParseJSON(input, &person)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}

	if person.Name != "Jane Doe" {
		t.Errorf("expected name 'Jane Doe', got %q", person.Name)
	}

	if person.Address.Street != "123 Main St" {
		t.Errorf("expected street '123 Main St', got %q", person.Address.Street)
	}

	if person.Address.City != "Anytown" {
		t.Errorf("expected city 'Anytown', got %q", person.Address.City)
	}
}
