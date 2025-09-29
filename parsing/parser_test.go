package parsing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseJSON_ValidJSON(t *testing.T) {
	testCases := []struct {
		name     string
		json     string
		target   interface{}
		expected interface{}
	}{
		{
			name:     "parse simple object",
			json:     `{"name": "test", "value": 123}`,
			target:   &map[string]interface{}{},
			expected: map[string]interface{}{"name": "test", "value": float64(123)},
		},
		{
			name:     "parse array",
			json:     `[1, 2, 3]`,
			target:   &[]int{},
			expected: []int{1, 2, 3},
		},
		{
			name:     "parse string",
			json:     `"hello world"`,
			target:   new(string),
			expected: "hello world",
		},
		{
			name:     "parse number",
			json:     `42`,
			target:   new(int),
			expected: 42,
		},
		{
			name:     "parse boolean",
			json:     `true`,
			target:   new(bool),
			expected: true,
		},
		{
			name:     "parse null",
			json:     `null`,
			target:   new(interface{}),
			expected: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := strings.NewReader(tc.json)
			err := ParseJSON(reader, tc.target)

			require.NoError(t, err)

			// Dereference pointers for comparison
			var actual interface{}
			switch v := tc.target.(type) {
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
				t.Fatalf("unsupported target type: %T", tc.target)
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestParseJSON_InvalidJSON(t *testing.T) {
	testCases := []struct {
		name   string
		json   string
		target interface{}
	}{
		{
			name:   "invalid JSON object",
			json:   `{invalid json}`,
			target: &map[string]interface{}{},
		},
		{
			name:   "empty string",
			json:   "",
			target: &map[string]interface{}{},
		},
		{
			name:   "incomplete JSON",
			json:   `{"incomplete": `,
			target: &map[string]interface{}{},
		},
		{
			name:   "wrong data type - trying to unmarshal string into int",
			json:   `"not-a-number"`,
			target: new(int),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := strings.NewReader(tc.json)
			err := ParseJSON(reader, tc.target)

			assert.Error(t, err)
			assert.Contains(t, err.Error(), "failed to parse JSON")
		})
	}
}

func TestParseJSON_ReadError(t *testing.T) {
	// Create a reader that will fail
	reader := &failingReader{}
	target := &map[string]interface{}{}
	err := ParseJSON(reader, target)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read data")
}

func TestParseString(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		separator string
		expected  []string
	}{
		{
			name:      "comma separated",
			input:     "a,b,c",
			separator: ",",
			expected:  []string{"a", "b", "c"},
		},
		{
			name:      "space separated",
			input:     "hello world test",
			separator: " ",
			expected:  []string{"hello", "world", "test"},
		},
		{
			name:      "pipe separated",
			input:     "x|y|z",
			separator: "|",
			expected:  []string{"x", "y", "z"},
		},
		{
			name:      "empty string",
			input:     "",
			separator: ",",
			expected:  []string{},
		},
		{
			name:      "single item",
			input:     "single",
			separator: ",",
			expected:  []string{"single"},
		},
		{
			name:      "multiple separators",
			input:     "a,,b",
			separator: ",",
			expected:  []string{"a", "", "b"},
		},
		{
			name:      "separator at start",
			input:     ",a,b",
			separator: ",",
			expected:  []string{"", "a", "b"},
		},
		{
			name:      "separator at end",
			input:     "a,b,",
			separator: ",",
			expected:  []string{"a", "b", ""},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := ParseString(tc.input, tc.separator)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestParseJSON_WithStruct(t *testing.T) {
	type Person struct {
		Name  string `json:"name"`
		Age   int    `json:"age"`
		Email string `json:"email"`
	}

	jsonData := `{
		"name": "John Doe",
		"age": 30,
		"email": "john@example.com"
	}`

	var person Person
	reader := strings.NewReader(jsonData)
	err := ParseJSON(reader, &person)

	require.NoError(t, err)
	assert.Equal(t, "John Doe", person.Name)
	assert.Equal(t, 30, person.Age)
	assert.Equal(t, "john@example.com", person.Email)
}

func TestParseJSON_WithNestedStruct(t *testing.T) {
	type Address struct {
		Street  string `json:"street"`
		City    string `json:"city"`
		Country string `json:"country"`
	}

	type Person struct {
		Name    string  `json:"name"`
		Age     int     `json:"age"`
		Address Address `json:"address"`
	}

	jsonData := `{
		"name": "Jane Smith",
		"age": 25,
		"address": {
			"street": "123 Main St",
			"city": "Anytown",
			"country": "USA"
		}
	}`

	var person Person
	reader := strings.NewReader(jsonData)
	err := ParseJSON(reader, &person)

	require.NoError(t, err)
	assert.Equal(t, "Jane Smith", person.Name)
	assert.Equal(t, 25, person.Age)
	assert.Equal(t, "123 Main St", person.Address.Street)
	assert.Equal(t, "Anytown", person.Address.City)
	assert.Equal(t, "USA", person.Address.Country)
}

// failingReader is a helper type that always fails to read
type failingReader struct{}

func (f *failingReader) Read(p []byte) (n int, err error) {
	return 0, assert.AnError
}
