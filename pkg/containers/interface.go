package containers

import (
	"context"
)

// ContainerClient defines the interface for container operations
// This allows for easy mocking and switching between Docker, Podman, etc.
type ContainerClient interface {
	// Image operations
	BuildImage(ctx context.Context, path, tag string, buildArgs map[string]string) error
	PushImage(ctx context.Context, imageName string) error
	ListImages(ctx context.Context, quiet bool) ([]string, error)
	RemoveImage(ctx context.Context, imageName string) error

	// Container operations
	ListContainers(ctx context.Context, all, quiet bool) ([]string, error)
	CreateContainer(ctx context.Context, config interface{}) (string, error)
	StartContainer(ctx context.Context, containerID string) error
	StopContainer(ctx context.Context, containerID string, timeout int) error
	RemoveContainer(ctx context.Context, containerID string) error
	GetContainerLogs(ctx context.Context, containerID string) (string, error)

	// Connection management
	Close() error
	Ping(ctx context.Context) error
}
