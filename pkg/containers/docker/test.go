package docker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

// TestResult represents the result of testing a container image
type TestResult struct {
	Success    bool
	Message    string
	StatusCode int
	Response   string
}

// TestImage tests a built container image by starting it and making an HTTP request
func TestImage(ctx context.Context, dockerClient *client.Client, imageName string) (*TestResult, error) {
	// Create container configuration
	exposedPorts := make(nat.PortSet)
	exposedPorts["80/tcp"] = struct{}{}

	containerConfig := &container.Config{
		Image:        imageName,
		ExposedPorts: exposedPorts,
	}

	hostConfig := &container.HostConfig{
		AutoRemove:      true, // Automatically remove container when it stops
		PublishAllPorts: true, // Automatically assign ports
	}

	// Create container
	createResp, err := dockerClient.ContainerCreate(ctx, containerConfig, hostConfig, nil, nil, "")
	if err != nil {
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to create test container: %v", err),
		}, nil
	}

	containerID := createResp.ID

	// Start container
	if err := dockerClient.ContainerStart(ctx, containerID, container.StartOptions{}); err != nil {
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to start test container: %v", err),
		}, nil
	}

	// Wait a moment for container to start
	time.Sleep(2 * time.Second)

	// Get container info to find the assigned port
	containerInfo, err := dockerClient.ContainerInspect(ctx, containerID)
	if err != nil {
		dockerClient.ContainerStop(ctx, containerID, container.StopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to inspect test container: %v", err),
		}, nil
	}

	// Find the mapped port
	var testPort string
	if ports, exists := containerInfo.NetworkSettings.Ports["80/tcp"]; exists && len(ports) > 0 {
		testPort = ports[0].HostPort
	} else {
		dockerClient.ContainerStop(ctx, containerID, container.StopOptions{})
		return &TestResult{
			Success: false,
			Message: "No port mapping found for container",
		}, nil
	}

	// Test HTTP endpoint
	testURL := fmt.Sprintf("http://localhost:%s", testPort)
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := httpClient.Get(testURL)
	if err != nil {
		dockerClient.ContainerStop(ctx, containerID, container.StopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to connect to container: %v", err),
		}, nil
	}
	defer resp.Body.Close()

	// Read response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		dockerClient.ContainerStop(ctx, containerID, container.StopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to read response: %v", err),
		}, nil
	}

	// Stop container (it will be auto-removed due to AutoRemove)
	dockerClient.ContainerStop(ctx, containerID, container.StopOptions{})

	// Check if response looks valid (contains expected content)
	responseStr := string(body)
	isValid := resp.StatusCode == 200 &&
		(strings.Contains(responseStr, "minecraft") ||
			strings.Contains(responseStr, "Modpack Information") ||
			strings.Contains(responseStr, "<title>"))

	result := &TestResult{
		StatusCode: resp.StatusCode,
		Response:   responseStr,
	}

	if isValid {
		result.Success = true
		result.Message = "Container test successful - HTTP endpoint responding correctly"
	} else {
		result.Success = false
		result.Message = fmt.Sprintf("Container test failed - unexpected response (status: %d)", resp.StatusCode)
	}

	return result, nil
}

// CleanupTestContainers removes any leftover test containers
func CleanupTestContainers(ctx context.Context, dockerClient *client.Client) error {
	containers, err := dockerClient.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return err
	}

	for _, cont := range containers {
		for _, name := range cont.Names {
			if strings.Contains(name, "test-") {
				dockerClient.ContainerStop(ctx, cont.ID, container.StopOptions{})
				dockerClient.ContainerRemove(ctx, cont.ID, container.RemoveOptions{Force: true})
			}
		}
	}

	return nil
}
