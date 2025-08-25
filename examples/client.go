package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gopteran/remora/pkg/models"
)

// APIResponse represents the standard API response structure
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// DaemonClient provides methods to interact with the remora daemon
type DaemonClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewDaemonClient creates a new daemon client
func NewDaemonClient(baseURL string) *DaemonClient {
	// Create HTTP client with TLS configuration for self-signed certificates
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	
	return &DaemonClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   30 * time.Second,
		},
	}
}

// GetStatus retrieves the daemon status
func (c *DaemonClient) GetStatus() (*APIResponse, error) {
	resp, err := c.httpClient.Get(c.baseURL + "/status")
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// GetHealth checks daemon health
func (c *DaemonClient) GetHealth() (*APIResponse, error) {
	resp, err := c.httpClient.Get(c.baseURL + "/health")
	if err != nil {
		return nil, fmt.Errorf("failed to get health: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// BuildContainer triggers a container build
func (c *DaemonClient) BuildContainer(buildOptions models.BuildOptions) (*APIResponse, error) {
	jsonData, err := json.Marshal(buildOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal build options: %w", err)
	}

	resp, err := c.httpClient.Post(c.baseURL+"/build", "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to build container: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// GetLogs retrieves logs for a container or daemon
func (c *DaemonClient) GetLogs(containerName string, tailLines int) (*APIResponse, error) {
	url := fmt.Sprintf("%s/logs?container=%s&tail=%d", c.baseURL, containerName, tailLines)
	
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to get logs: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// CreateContainer creates a new container
func (c *DaemonClient) CreateContainer(container models.Container) (*APIResponse, error) {
	jsonData, err := json.Marshal(container)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal container: %w", err)
	}

	resp, err := c.httpClient.Post(c.baseURL+"/containers", "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create container: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// ListContainers retrieves all containers
func (c *DaemonClient) ListContainers() (*APIResponse, error) {
	resp, err := c.httpClient.Get(c.baseURL + "/containers")
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

// StopDaemon stops the daemon
func (c *DaemonClient) StopDaemon() (*APIResponse, error) {
	resp, err := c.httpClient.Post(c.baseURL+"/stop", "application/json", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to stop daemon: %w", err)
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &apiResp, nil
}

func main() {
	// Example usage of the daemon client
	client := NewDaemonClient("https://localhost:8443")

	// Check daemon health
	fmt.Println("=== Checking Daemon Health ===")
	health, err := client.GetHealth()
	if err != nil {
		log.Printf("Error getting health: %v", err)
	} else {
		fmt.Printf("Health Response: %+v\n", health)
	}

	// Get daemon status
	fmt.Println("\n=== Getting Daemon Status ===")
	status, err := client.GetStatus()
	if err != nil {
		log.Printf("Error getting status: %v", err)
	} else {
		fmt.Printf("Status Response: %+v\n", status)
	}

	// List containers
	fmt.Println("\n=== Listing Containers ===")
	containers, err := client.ListContainers()
	if err != nil {
		log.Printf("Error listing containers: %v", err)
	} else {
		fmt.Printf("Containers Response: %+v\n", containers)
	}

	// Example: Create a container
	fmt.Println("\n=== Creating Container ===")
	container := models.Container{
		Name:  "test-nginx",
		Image: "nginx",
		Tag:   "latest",
		Ports: []string{"80:8080"},
		Environment: map[string]string{
			"ENV": "development",
		},
	}

	createResp, err := client.CreateContainer(container)
	if err != nil {
		log.Printf("Error creating container: %v", err)
	} else {
		fmt.Printf("Create Container Response: %+v\n", createResp)
	}

	// Example: Build a container
	fmt.Println("\n=== Building Container ===")
	buildOptions := models.BuildOptions{
		Dockerfile: "./Dockerfile",
		Context:    ".",
		Tags:       []string{"my-app"},
		BuildArgs: map[string]string{
			"VERSION": "1.0.0",
		},
	}

	buildResp, err := client.BuildContainer(buildOptions)
	if err != nil {
		log.Printf("Error building container: %v", err)
	} else {
		fmt.Printf("Build Container Response: %+v\n", buildResp)
	}

	// Get logs
	fmt.Println("\n=== Getting Logs ===")
	logs, err := client.GetLogs("", 50) // Empty container name gets daemon logs
	if err != nil {
		log.Printf("Error getting logs: %v", err)
	} else {
		fmt.Printf("Logs Response: %+v\n", logs)
	}
}
