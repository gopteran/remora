package docker

import (
	"context"
	"fmt"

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
