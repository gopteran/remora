package docker

import (
	"context"
	"fmt"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
)

// DockerClient wraps Docker client functionality and provides a unified interface
type DockerClient struct {
	ctx    context.Context
	client *client.Client
}

// NewDockerClient creates a new Docker client using Docker Go SDK
func NewDockerClient() (*DockerClient, error) {
	ctx := context.Background()

	// Create Docker client with default settings (uses DOCKER_HOST env var if set)
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &DockerClient{
		ctx:    ctx,
		client: cli,
	}, nil
}

// Close closes the Docker client connection
func (c *DockerClient) Close() error {
	return c.client.Close()
}

// GetContext returns the context associated with this client
func (c *DockerClient) GetContext() context.Context {
	return c.ctx
}

// GetClient returns the underlying Docker client
func (c *DockerClient) GetClient() *client.Client {
	return c.client
}

// ListImages lists Docker images
func ListImages(client *DockerClient, quiet bool) ([]string, error) {
	images, err := client.client.ImageList(client.ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}

	var result []string
	for _, img := range images {
		if quiet {
			// Just show image ID
			result = append(result, img.ID[:12])
		} else {
			// Show formatted output
			repository := "<none>"
			tag := "<none>"
			if len(img.RepoTags) > 0 && img.RepoTags[0] != "<none>:<none>" {
				parts := strings.Split(img.RepoTags[0], ":")
				if len(parts) == 2 {
					repository = parts[0]
					tag = parts[1]
				}
			}

			// Format size
			size := fmt.Sprintf("%.1fMB", float64(img.Size)/(1024*1024))

			// Format created time (simplified)
			created := "unknown"

			line := fmt.Sprintf("%s\t\t%s\t\t%s\t\t%s\t\t%s",
				repository, tag, img.ID[:12], created, size)
			result = append(result, line)
		}
	}

	return result, nil
}

// ListContainers lists Docker containers
func ListContainers(client *DockerClient, all bool, quiet bool) ([]string, error) {
	containers, err := client.client.ContainerList(client.ctx, container.ListOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}

	var result []string
	for _, cont := range containers {
		if quiet {
			// Just show container ID
			result = append(result, cont.ID[:12])
		} else {
			// Show formatted output
			image := cont.Image
			command := cont.Command
			if len(command) > 20 {
				command = command[:17] + "..."
			}

			// Format names
			names := ""
			if len(cont.Names) > 0 {
				names = strings.TrimPrefix(cont.Names[0], "/")
			}

			// Format ports
			ports := ""
			if len(cont.Ports) > 0 {
				ports = fmt.Sprintf("%d->%d", cont.Ports[0].PublicPort, cont.Ports[0].PrivatePort)
			}

			line := fmt.Sprintf("%s\t\t%s\t\t%s\t\t%s\t\t%s\t\t%s\t\t%s",
				cont.ID[:12], image, command, "unknown", cont.Status, ports, names)
			result = append(result, line)
		}
	}

	return result, nil
}
