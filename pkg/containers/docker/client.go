package docker

import (
	"context"
	"fmt"
	"strings"
	"time"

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
func (c *DockerClient) ListImages(quiet bool) ([]string, error) {
	images, err := c.client.ImageList(c.ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}

	var result []string
	for _, img := range images {
		if quiet {
			result = append(result, img.ID[:12])
			continue
		}

		repo, tag := "<none>", "<none>"
		if len(img.RepoTags) > 0 && img.RepoTags[0] != "<none>:<none>" {
			parts := strings.SplitN(img.RepoTags[0], ":", 2)
			if len(parts) == 2 {
				repo, tag = parts[0], parts[1]
			}
		}

		created := time.Unix(img.Created, 0).Format("2006-01-02 15:04:05")
		size := humanSize(img.Size)

		line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s",
			repo, tag, img.ID[:12], created, size)
		result = append(result, line)
	}

	return result, nil
}

// ListContainers lists Docker containers
func (c *DockerClient) ListContainers(all bool, quiet bool) ([]string, error) {
	containers, err := c.client.ContainerList(c.ctx, container.ListOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}

	var result []string
	for _, cont := range containers {
		if quiet {
			result = append(result, cont.ID[:12])
			continue
		}

		image := cont.Image
		command := cont.Command
		if len(command) > 20 {
			command = command[:17] + "..."
		}

		created := time.Unix(cont.Created, 0).Format("2006-01-02 15:04:05")

		names := "<none>"
		if len(cont.Names) > 0 {
			names = strings.TrimPrefix(cont.Names[0], "/")
		}

		ports := "<none>"
		if len(cont.Ports) > 0 {
			var portList []string
			for _, p := range cont.Ports {
				if p.PublicPort != 0 {
					portList = append(portList, fmt.Sprintf("%d->%d/%s", p.PublicPort, p.PrivatePort, p.Type))
				} else {
					portList = append(portList, fmt.Sprintf("%d/%s", p.PrivatePort, p.Type))
				}
			}
			ports = strings.Join(portList, ", ")
		}

		line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s",
			cont.ID[:12], image, command, created, cont.Status, ports, names)
		result = append(result, line)
	}

	return result, nil
}

// humanSize converts bytes into a human-readable string
func humanSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%dB", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%cB",
		float64(bytes)/float64(div), "kMGTPE"[exp])
}
