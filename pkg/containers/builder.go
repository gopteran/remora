package containers

import (
	// Standard packages
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
	// Own packages
	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/pkg/utils"
	// Remote packages
	"github.com/containers/buildah/define"
	"github.com/containers/podman/v4/pkg/domain/entities"
)

// Builder wraps Podman functionality
type Builder struct {
	ImageEngine entities.ImageEngine
}

func NewBuilder(imageEngine entities.ImageEngine) *Builder {
	return &Builder{ImageEngine: imageEngine}
}

// prepareContainerfile generates a Containerfile from a Go text/template
func prepareContainerfile(topDir string, metadata map[string]string) ([]byte, error) {
	data, err := boilerplates.GetFile("Containerfile")
	if err != nil {
		return nil, fmt.Errorf("failed to get Containerfile template: %w", err)
	}

	tmpl, err := template.New("Containerfile").Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse Containerfile template: %w", err)
	}


	metadata["TopDir"] = topDir

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, metadata); err != nil {
		return nil, fmt.Errorf("failed to render Containerfile: %w", err)
	}

	return buf.Bytes(), nil
}

// BuildImage builds a Podman image from the template + metadata
func BuildImage(ctx context.Context, topDir, imageName string, metadata map[string]string) error {
	b := NewBuilder()
	cfBytes, err := prepareContainerfile(topDir, metadata)
	if err != nil {
		return err
	}

	cfPath := filepath.Join(topDir, "Containerfile")
	if err := os.WriteFile(cfPath, cfBytes, 0644); err != nil {
		return fmt.Errorf("failed to write Containerfile: %w", err)
	}

	buildOptions := entities.BuildOptions{
		BuildOptions: define.BuildOptions{
			PullPolicy: define.PullIfNewer,
			ContextDirectory: topDir,
			// Set main registry to private one
			Registry: "gopteran.org",
			// The dockerignore file is most well known, hence why we use that one
			IgnoreFile: utils.GetEnv("IGNORE_FILE", ".dockerignore"),
			// Default exclude patterns for the build context
			Excludes: []string{
				"**/.git",
				"**/.github",
				"**/.gitlab",
				"**/node_modules",
				"**/tmp",
			},

		},
	}

	// Set the image tag/name after the build by using the first parameter as containerfiles
	buildReport, err := b.ImageEngine.Build(ctx, []string{cfPath}, buildOptions)
	if err != nil {
		return fmt.Errorf("failed to build image: %w", err)
	}

	// Tag the built image with the desired name
	if len(buildReport.ID) > 0 {
		fmt.Printf("Built image with ID: %s\n", buildReport.ID)
	}

	return nil
}
