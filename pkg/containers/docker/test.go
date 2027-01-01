package docker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

var port80 = network.MustParsePort("80/tcp")

// ImageTester handles all Docker image testing operations
type ImageTester struct {
	client *DockerClient
}

// NewImageTester creates a new image tester
func NewImageTester(dockerClient *DockerClient) *ImageTester {
	return &ImageTester{
		client: dockerClient,
	}
}

// TestResult represents the result of testing a container image
type TestResult struct {
	Success    bool
	Message    string
	StatusCode int
	Response   string
}

// TestImage tests a built container image by starting it and making an HTTP request
func (t *ImageTester) TestImage(imageName string) error {
	// FAIL FAST: Validate image name
	if imageName == "" {
		return fmt.Errorf("FATAL: cannot test - image name is empty")
	}

	// FAIL FAST: Verify the image exists locally before testing
	_, err := t.client.GetClient().ImageInspect(t.client.GetContext(), imageName)
	if err != nil {
		return fmt.Errorf("FATAL: image '%s' not found locally - cannot test non-existent image: %w", imageName, err)
	}

	// Create a container from the image
	containerConfig := &container.Config{
		Image:        imageName,
		ExposedPorts: network.PortSet{port80: {}},
	}

	hostConfig := &container.HostConfig{
		PortBindings: network.PortMap{
			port80: {{HostPort: "0"}}, // Use random available port
		},
		AutoRemove: true, // Automatically remove container when it stops
	}

	// Create the container
	containerResp, err := t.client.GetClient().ContainerCreate(t.client.GetContext(), client.ContainerCreateOptions{Config: containerConfig, HostConfig: hostConfig})
	if err != nil {
		return fmt.Errorf("FATAL: failed to create test container: %w", err)
	}

	// Start the container
	if _, err := t.client.GetClient().ContainerStart(t.client.GetContext(), containerResp.ID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("failed to start test container: %w", err)
	}

	// Give the container a moment to start
	time.Sleep(2 * time.Second)

	// Check if container is running
	infoRes, err := t.client.GetClient().ContainerInspect(t.client.GetContext(), containerResp.ID, client.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf("failed to inspect test container: %w", err)
	}

	containerInfo := infoRes.Container
	if !containerInfo.State.Running {
		// Get container logs to see what went wrong
		logs, _ := t.client.GetClient().ContainerLogs(t.client.GetContext(), containerResp.ID, client.ContainerLogsOptions{
			ShowStdout: true,
			ShowStderr: true,
		})
		if logs != nil {
			defer logs.Close()
		}
		return fmt.Errorf("test container failed to start or exited")
	}

	// Get the port that was assigned
	var testPort string
	for port, bindings := range containerInfo.NetworkSettings.Ports {
		if port == port80 && len(bindings) > 0 {
			testPort = bindings[0].HostPort
			break
		}
	}

	if testPort == "" {
		return fmt.Errorf("could not find exposed port for test container")
	}

	// Try to make an HTTP request to test the container
	testURL := fmt.Sprintf("http://localhost:%s", testPort)
	httpClient := &http.Client{Timeout: 5 * time.Second}

	resp, err := httpClient.Get(testURL)
	if err != nil {
		return fmt.Errorf("failed to connect to test container: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("test container returned status %d", resp.StatusCode)
	}

	// Read a bit of the response to ensure it's working
	body := make([]byte, 100)
	_, err = resp.Body.Read(body)
	if err != nil && err != io.EOF {
		return fmt.Errorf("failed to read response from test container: %w", err)
	}

	// Stop the container (it will be auto-removed due to AutoRemove flag)
	t.client.GetClient().ContainerStop(t.client.GetContext(), containerResp.ID, client.ContainerStopOptions{})

	return nil
}

// TestImageDetailed tests a built container image and returns detailed results
func (t *ImageTester) TestImageDetailed(imageName string) (*TestResult, error) {
	// Create container configuration
	exposedPorts := network.PortSet{port80: {}}

	containerConfig := &container.Config{
		Image:        imageName,
		ExposedPorts: exposedPorts,
	}

	hostConfig := &container.HostConfig{
		AutoRemove:      true, // Automatically remove container when it stops
		PublishAllPorts: true, // Automatically assign ports
	}

	// Create container
	createResp, err := t.client.GetClient().ContainerCreate(t.client.GetContext(), client.ContainerCreateOptions{Config: containerConfig, HostConfig: hostConfig})
	if err != nil {
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to create test container: %v", err),
		}, nil
	}

	containerID := createResp.ID

	// Start container
	if _, err := t.client.GetClient().ContainerStart(t.client.GetContext(), containerID, client.ContainerStartOptions{}); err != nil {
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to start test container: %v", err),
		}, nil
	}

	// Wait a moment for container to start
	time.Sleep(2 * time.Second)

	// Get container info to find the assigned port
	infoRes, err := t.client.GetClient().ContainerInspect(t.client.GetContext(), containerID, client.ContainerInspectOptions{})
	if err != nil {
		t.client.GetClient().ContainerStop(t.client.GetContext(), containerID, client.ContainerStopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to inspect test container: %v", err),
		}, nil
	}

	containerInfo := infoRes.Container

	// Find the mapped port
	var testPort string
	if ports, exists := containerInfo.NetworkSettings.Ports[port80]; exists && len(ports) > 0 {
		testPort = ports[0].HostPort
	} else {
		t.client.GetClient().ContainerStop(t.client.GetContext(), containerID, client.ContainerStopOptions{})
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
		t.client.GetClient().ContainerStop(t.client.GetContext(), containerID, client.ContainerStopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to connect to container: %v", err),
		}, nil
	}
	defer resp.Body.Close()

	// Read response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.client.GetClient().ContainerStop(t.client.GetContext(), containerID, client.ContainerStopOptions{})
		return &TestResult{
			Success: false,
			Message: fmt.Sprintf("Failed to read response: %v", err),
		}, nil
	}

	// Stop container (it will be auto-removed due to AutoRemove)
	t.client.GetClient().ContainerStop(t.client.GetContext(), containerID, client.ContainerStopOptions{})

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
func (t *ImageTester) CleanupTestContainers() error {
	containers, err := t.client.GetClient().ContainerList(t.client.GetContext(), client.ContainerListOptions{All: true})
	if err != nil {
		return err
	}

	for _, cont := range containers.Items {
		for _, name := range cont.Names {
			if strings.Contains(name, "test-") {
				t.client.GetClient().ContainerStop(t.client.GetContext(), cont.ID, client.ContainerStopOptions{})
				t.client.GetClient().ContainerRemove(t.client.GetContext(), cont.ID, client.ContainerRemoveOptions{Force: true})
			}
		}
	}

	return nil
}

// TestImage tests a built container image by starting it and making an HTTP request (backward compatibility)
func TestImage(ctx context.Context, dockerClient *client.Client, imageName string) (*TestResult, error) {
	// Create a DockerClient wrapper from the raw client
	dockerClientWrapper := &DockerClient{
		ctx:    ctx,
		client: dockerClient,
	}

	tester := NewImageTester(dockerClientWrapper)
	return tester.TestImageDetailed(imageName)
}

// CleanupTestContainers removes any leftover test containers (backward compatibility)
func CleanupTestContainers(ctx context.Context, dockerClient *client.Client) error {
	// Create a DockerClient wrapper from the raw client
	dockerClientWrapper := &DockerClient{
		ctx:    ctx,
		client: dockerClient,
	}

	tester := NewImageTester(dockerClientWrapper)
	return tester.CleanupTestContainers()
}
