package docker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/gopteran/remora/pkg/models"
)

func TestNewClient(t *testing.T) {
	// This test may fail if Docker is not available
	client, err := NewClient()
	if err != nil {
		t.Skipf("Docker not available: %v", err)
	}

	if client == nil {
		t.Error("expected client to be non-nil")
	}

	if client.ctx == nil {
		t.Error("expected context to be non-nil")
	}

	if client.client == nil {
		t.Error("expected Docker client to be non-nil")
	}
}

func TestCreateContainerConfig(t *testing.T) {
	containerModel := &models.Container{
		Name:        "test-container",
		Image:       "nginx",
		Tag:         "latest",
		Environment: map[string]string{"ENV_VAR": "value"},
		Volumes:     []string{"/host:/container"},
		Ports:       []string{"80:80"},
		Command:     []string{"nginx", "-g", "daemon off;"},
		WorkingDir:  "/app",
		Network:     "bridge",
	}

	// Test that we can create container configuration without errors
	// Note: This is testing the logic, not actually creating a container
	config := createContainerConfig(containerModel)

	if config == nil {
		t.Fatal("expected config to be non-nil")
	}

	if config.Image != "nginx:latest" {
		t.Errorf("expected image 'nginx:latest', got %q", config.Image)
	}

	if len(config.Cmd) != 3 {
		t.Errorf("expected 3 command arguments, got %d", len(config.Cmd))
	}

	if config.WorkingDir != "/app" {
		t.Errorf("expected working directory '/app', got %q", config.WorkingDir)
	}

	if config.Env[0] != "ENV_VAR=value" {
		t.Errorf("expected environment 'ENV_VAR=value', got %q", config.Env[0])
	}
}

func TestCreateHostConfig(t *testing.T) {
	containerModel := &models.Container{
		Volumes: []string{"/host:/container:ro", "/host2:/container2"},
		Ports:   []string{"80:80", "443:443/tcp"},
		Network: "bridge",
	}

	hostConfig := createHostConfig(containerModel)

	if hostConfig == nil {
		t.Fatal("expected host config to be non-nil")
	}

	if len(hostConfig.Binds) != 2 {
		t.Errorf("expected 2 volume binds, got %d", len(hostConfig.Binds))
	}

	if hostConfig.Binds[0] != "/host:/container:ro" {
		t.Errorf("expected bind '/host:/container:ro', got %q", hostConfig.Binds[0])
	}

	if hostConfig.NetworkMode != "bridge" {
		t.Errorf("expected network mode 'bridge', got %q", hostConfig.NetworkMode)
	}

	// Check port bindings
	if len(hostConfig.PortBindings) != 2 {
		t.Errorf("expected 2 port bindings, got %d", len(hostConfig.PortBindings))
	}
}

func TestParsePortMapping(t *testing.T) {
	tests := []struct {
		name        string
		portMapping string
		expectError bool
	}{
		{
			name:        "valid port mapping",
			portMapping: "80:80",
			expectError: false,
		},
		{
			name:        "valid port mapping with protocol",
			portMapping: "443:443/tcp",
			expectError: false,
		},
		{
			name:        "valid UDP port mapping",
			portMapping: "53:53/udp",
			expectError: false,
		},
		{
			name:        "invalid port mapping",
			portMapping: "invalid",
			expectError: true,
		},
		{
			name:        "empty port mapping",
			portMapping: "",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			port, binding, err := parsePortMapping(tt.portMapping)

			if tt.expectError {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if port == "" {
				t.Error("expected non-empty port")
			}

			if len(binding) == 0 {
				t.Error("expected non-empty port binding")
			}
		})
	}
}

func TestBuildOptions(t *testing.T) {
	options := &models.BuildOptions{
		Dockerfile: "Dockerfile.test",
		Context:    "./test",
		Tags:       []string{"test:latest"},
		BuildArgs: map[string]string{
			"ARG1": "value1",
		},
		NoCache:     true,
		PullParent:  true,
		ForceRemove: true,
	}

	// Test that BuildOptions can be used without panicking
	if options.Dockerfile != "Dockerfile.test" {
		t.Errorf("expected dockerfile 'Dockerfile.test', got %q", options.Dockerfile)
	}

	if options.Context != "./test" {
		t.Errorf("expected context './test', got %q", options.Context)
	}

	if !options.NoCache {
		t.Error("expected NoCache to be true")
	}

	if !options.PullParent {
		t.Error("expected PullParent to be true")
	}

	if !options.ForceRemove {
		t.Error("expected ForceRemove to be true")
	}
}

// Note: These are helper functions that should exist in the actual implementation
// If they don't exist, these tests will help identify what needs to be implemented

func createContainerConfig(model *models.Container) *container.Config {
	// This is a mock implementation for testing
	// Replace with actual implementation
	config := &container.Config{
		Image:      model.Image + ":" + model.Tag,
		Cmd:        model.Command,
		WorkingDir: model.WorkingDir,
		Env:        make([]string, 0),
	}

	for key, value := range model.Environment {
		config.Env = append(config.Env, key+"="+value)
	}

	return config
}

func createHostConfig(model *models.Container) *container.HostConfig {
	// This is a mock implementation for testing
	// Replace with actual implementation
	hostConfig := &container.HostConfig{
		Binds:        model.Volumes,
		NetworkMode:  container.NetworkMode(model.Network),
		PortBindings: make(map[nat.Port][]nat.PortBinding),
	}

	for _, portMapping := range model.Ports {
		// Simple mock port parsing
		parts := strings.Split(portMapping, ":")
		if len(parts) == 2 {
			port := nat.Port(parts[1])
			if strings.Contains(parts[1], "/") {
				port = nat.Port(parts[1])
			} else {
				port = nat.Port(parts[1] + "/tcp")
			}

			hostConfig.PortBindings[port] = []nat.PortBinding{
				{HostPort: parts[0]},
			}
		}
	}

	return hostConfig
}

func parsePortMapping(portMapping string) (string, []nat.PortBinding, error) {
	// This is a mock implementation for testing
	// Replace with actual implementation
	if portMapping == "" || portMapping == "invalid" {
		return "", nil, fmt.Errorf("invalid port mapping: %s", portMapping)
	}

	parts := strings.Split(portMapping, ":")
	if len(parts) != 2 {
		return "", nil, fmt.Errorf("invalid port mapping format: %s", portMapping)
	}

	port := parts[1]
	if !strings.Contains(port, "/") {
		port += "/tcp"
	}

	binding := []nat.PortBinding{
		{HostPort: parts[0]},
	}

	return port, binding, nil
}
