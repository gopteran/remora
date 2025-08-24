package docker

import (
	"bytes"
	"context"
	"fmt"
	"text/template"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/gopteran/remora/boilerplates"
)

// Builder wraps Docker functionality for building images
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

// PrepareContainerfile renders a Containerfile from a template and metadata
func PrepareContainerfile(topDir string, metadata map[string]string, devMode bool) ([]byte, error) {
	if topDir == "" {
		return nil, fmt.Errorf("template directory cannot be empty")
	}

	templateName := "Containerfile"
	if devMode {
		templateName = "Containerfile.test"
	}

	data, err := boilerplates.GetFile(templateName)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s template: %w", templateName, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s template is empty", templateName)
	}

	metadata["TopDir"] = topDir

	tmpl, err := template.New("Containerfile").Funcs(template.FuncMap{
		"default": func(defaultVal, actualVal string) string {
			if actualVal == "" {
				return defaultVal
			}
			return actualVal
		},
	}).Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse Containerfile template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, metadata); err != nil {
		return nil, fmt.Errorf("failed to render Containerfile: %w", err)
	}

	return buf.Bytes(), nil
}

// BuildImageWithEngine builds a Docker image from templates + metadata
func BuildImageWithEngine(ctx context.Context, dockerClient *client.Client, topDir, imageName string, metadata map[string]string, devMode bool) (string, error) {
	b := NewBuilder(dockerClient)

	clientWrapper := &Client{
		ctx:    ctx,
		client: dockerClient,
	}

	cfBytes, err := PrepareContainerfile(topDir, metadata, devMode)
	if err != nil {
		return "", err
	}

	buildContext, err := clientWrapper.createBuildContext(topDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("failed to create build context: %w", err)
	}

	buildOpts := types.ImageBuildOptions{
		Tags:        []string{imageName},
		Dockerfile:  "Containerfile",
		Remove:      true,
		ForceRemove: true,
		PullParent:  true,
	}

	buildResp, err := b.client.ImageBuild(ctx, buildContext, buildOpts)
	if err != nil {
		return "", fmt.Errorf("failed to build image: %w", err)
	}
	defer buildResp.Body.Close()

	// TODO: parse build output properly instead of just discarding
	_, _ = buildResp.Body.Read(make([]byte, 1024))

	images, err := b.client.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to list images: %w", err)
	}

	for _, img := range images {
		for _, tag := range img.RepoTags {
			if tag == imageName {
				return img.ID, nil
			}
		}
	}

	return "", fmt.Errorf("built image not found for tag %q", imageName)
}
