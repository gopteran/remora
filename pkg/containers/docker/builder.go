package docker

import (
	// Standard packages
	"bytes"
	"context"
	"fmt"
	"strings"
	"text/template"

	// Own packages
	"github.com/gopteran/remora/boilerplates"

	// Remote packages
	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

// Builder wraps Docker functionality
type Builder struct {
	client *client.Client
	ctx    context.Context
}

func NewBuilder(dockerClient *client.Client) *Builder {
	return &Builder{
		client: dockerClient,
		ctx:    context.Background(),
	}
}

// PrepareContainerfile generates a Containerfile from a Go text/template
func PrepareContainerfile(topDir string, metadata map[string]string, devMode bool) ([]byte, error) {
	var templateName string
	if devMode {
		templateName = "Containerfile.test"
	} else {
		templateName = "Containerfile"
	}

	data, err := boilerplates.GetFile(templateName)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s template: %w", templateName, err)
	}

	metadata["TopDir"] = topDir

	if devMode {
		// For Containerfile.test, use simple string replacement
		content := string(data)

		// Replace placeholders with actual values
		replacements := map[string]string{
			"{{GAME}}":         metadata["Game"],
			"{{MODID}}":        metadata["ModId"],
			"{{RUNTIME}}":      metadata["Runtime"],
			"{{MOD_NAME}}":     metadata["PackageName"],
			"{{MOD_VERSION}}":  metadata["PackageVersion"],
			"{{DOWNLOAD_URL}}": metadata["DownloadUrl"],
			"{{GAME_VERSION}}": metadata["GameVersion"],
		}

		for placeholder, value := range replacements {
			if value == "" {
				// Provide defaults for empty values
				switch placeholder {
				case "{{GAME}}":
					value = "minecraft"
				case "{{MODID}}":
					value = "ATM10TTS"
				case "{{RUNTIME}}":
					value = "java-17"
				case "{{MOD_NAME}}":
					value = "my-mod"
				case "{{MOD_VERSION}}":
					value = "1.0.0"
				case "{{DOWNLOAD_URL}}":
					value = "https://example.com/download"
				case "{{GAME_VERSION}}":
					value = "1.0.0"
				}
			}
			content = strings.Replace(content, placeholder, value, -1)
		}

		return []byte(content), nil
	} else {
		// For regular Containerfile, use Go template processing
		tmpl := template.New("Containerfile").Funcs(template.FuncMap{
			"default": func(defaultVal, actualVal string) string {
				if actualVal == "" {
					return defaultVal
				}
				return actualVal
			},
		})

		tmpl, err = tmpl.Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("failed to parse Containerfile template: %w", err)
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, metadata); err != nil {
			return nil, fmt.Errorf("failed to render Containerfile: %w", err)
		}

		return buf.Bytes(), nil
	}
}

// BuildImageWithEngine builds a Docker image from the template + metadata
func BuildImageWithEngine(ctx context.Context, dockerClient *client.Client, topDir, imageName string, metadata map[string]string, devMode bool) (string, error) {
	b := NewBuilder(dockerClient)

	// Create Docker client wrapper for build context creation
	clientWrapper := &Client{
		ctx:    ctx,
		client: dockerClient,
	}

	// Prepare the Containerfile
	cfBytes, err := PrepareContainerfile(topDir, metadata, devMode)
	if err != nil {
		return "", err
	}

	// Create build context as tar archive
	buildContext, err := clientWrapper.createBuildContext(topDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("failed to create build context: %w", err)
	}

	// Build options for Docker
	buildOptions := types.ImageBuildOptions{
		Tags:           []string{imageName},
		Dockerfile:     "Containerfile",
		Remove:         true,
		ForceRemove:    true,
		PullParent:     true,
		SuppressOutput: false,
		// Use .dockerignore file if it exists
		Context: buildContext,
	}

	// Build the image using Docker API
	buildResponse, err := b.client.ImageBuild(ctx, buildContext, buildOptions)
	if err != nil {
		return "", fmt.Errorf("failed to build image: %w", err)
	}
	defer buildResponse.Body.Close()

	// Read build output (optional, for logging)
	buildOutput := make([]byte, 1024)
	_, _ = buildResponse.Body.Read(buildOutput)

	// Get the built image ID by listing images and finding our tag
	images, err := b.client.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to list images: %w", err)
	}

	// Find the image we just built
	for _, img := range images {
		for _, tag := range img.RepoTags {
			if tag == imageName {
				return img.ID, nil
			}
		}
	}

	return "", fmt.Errorf("built image not found in image list")
}
