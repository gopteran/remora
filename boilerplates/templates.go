package boilerplates

import (
	"embed"
	"fmt"

	"github.com/xrash/smetrics"
)

//go:embed *
var boilerplates embed.FS

func GetFile(name string) ([]byte, error) {
	data, err := boilerplates.ReadFile(name)
	if err == nil {
		return data, nil
	}

	// if not found, try to suggest a similar file
	files, _ := boilerplates.ReadDir(".")
	bestMatch := ""
	bestScore := 0.0

	for _, f := range files {
		score := smetrics.JaroWinkler(name, f.Name(), 0.7, 4)
		if score > bestScore {
			bestScore = score
			bestMatch = f.Name()
		}
	}

	if bestScore >= 0.9 { // threshold for "close enough"
		return nil, fmt.Errorf("boilerplates %s not found. Did you mean %q?", name, bestMatch)
	}

	return nil, fmt.Errorf("boilerplates %s not found", name)
}
