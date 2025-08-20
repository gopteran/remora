package boilerplates

import (
	"embed"
	"fmt"
)

//go:embed *
var boilerplates embed.FS

func GetFile(name string) ([]byte, error) {
	data, err := boilerplates.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("boilerplates %s not found: %w", name, err)
	}
	return data, nil
}
