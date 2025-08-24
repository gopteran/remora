package docker

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
)

// Client wraps Docker client functionality
type Client struct {
	ctx    context.Context
	client *client.Client
}

// NewClient creates a new Docker client using Docker Go SDK
func NewClient() (*Client, error) {
	ctx := context.Background()

	// Create Docker client with default settings (uses DOCKER_HOST env var if set)
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &Client{
		ctx:    ctx,
		client: cli,
	}, nil
}

// BuildImage is a simplified wrapper that handles the full build process
func BuildImage(contextDir string) error {
	_, err := BuildImageWithDevMode(contextDir, false)
	return err
}

// BuildImageWithDevMode is a wrapper that handles the full build process with dev mode option
func BuildImageWithDevMode(contextDir string, devMode bool) (string, error) {
	// Use current directory if contextDir is empty
	if contextDir == "" {
		var err error
		contextDir, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("failed to get current directory: %w", err)
		}
	}

	dockerClient, err := NewClient()
	if err != nil {
		return "", fmt.Errorf("failed to create Docker client: %w", err)
	}
	defer dockerClient.client.Close()

	// Load configuration to check for dev mode
	cfg, err := config.Load("")
	if err != nil {
		// If config loading fails, use default (non-dev mode)
		cfg = config.DefaultConfig()
	}

	// Normalize the context directory path
	contextDir, err = filepath.Abs(contextDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve context directory path: %w", err)
	}

	// Load manifest from the context directory
	manifest, err := models.LoadManifest(contextDir)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to load manifest.json - ensure project has valid manifest: %w", err)
	}

	// FAIL FAST: Validate manifest contains required data
	if manifest.Name == "" {
		return "", fmt.Errorf("FATAL: manifest.json missing required 'name' field")
	}
	if manifest.Version == "" {
		return "", fmt.Errorf("FATAL: manifest.json missing required 'version' field")
	}

	// Convert manifest to container metadata
	metadata := manifest.ToContainerMetadata()

	// Generate image name from manifest
	imageName := generateImageName(manifest)

	// Convert metadata struct to map[string]string for template rendering
	metadataMap := map[string]string{
		"Game":           metadata.Game,
		"ModId":          metadata.ModId,
		"Runtime":        metadata.Runtime,
		"PackageName":    metadata.PackageName,
		"PackageVersion": metadata.PackageVersion,
		"DownloadUrl":    metadata.DownloadUrl,
		"GameVersion":    metadata.GameVersion,
	}

	// Use the provided devMode parameter, or fall back to config
	finalDevMode := devMode || cfg.Build.Dev

	// Build the image using Docker API
	imageID, err := dockerClient.buildImageWithDocker(contextDir, imageName, metadataMap, finalDevMode)
	if err != nil {
		return "", fmt.Errorf("failed to build image: %w", err)
	}

	containerfileType := "Containerfile"
	if finalDevMode {
		containerfileType = "Containerfile.test"
	}

	fmt.Printf("✅ Successfully built image: %s (ID: %s) using %s\n", imageName, imageID[:12], containerfileType)

	// Test the image immediately after building
	fmt.Println("🧪 Testing image...")
	if err := dockerClient.testImage(imageName); err != nil {
		return "", fmt.Errorf("image test failed: %w", err)
	}

	fmt.Println("✅ Image works!")

	// Return the image name for potential pushing
	return imageName, nil
}

// PushImage is a public wrapper for pushing images
func PushImage(imageTag string) error {
	// FAIL FAST: Validate image tag
	if imageTag == "" {
		return fmt.Errorf("FATAL: cannot push - image tag is empty")
	}

	// Create Docker client
	dockerClient, err := NewClient()
	if err != nil {
		return fmt.Errorf("FATAL: failed to create Docker client: %w", err)
	}
	defer dockerClient.client.Close()

	// HARDCODED: Generate proper tag for private registry (cannot be changed)
	const PRIVATE_REGISTRY = "registry.gopteran.dev"
	registryTag := GenerateImageTag(imageTag, PRIVATE_REGISTRY)

	// FAIL FAST: Verify the image exists locally before attempting to tag/push
	_, _, err = dockerClient.client.ImageInspectWithRaw(dockerClient.ctx, imageTag)
	if err != nil {
		return fmt.Errorf("FATAL: image '%s' not found locally - cannot push non-existent image: %w", imageTag, err)
	}

	// Tag the image for the registry
	if err := dockerClient.client.ImageTag(dockerClient.ctx, imageTag, registryTag); err != nil {
		return fmt.Errorf("FATAL: failed to tag image for registry: %w", err)
	}

	// Push with hardcoded options (private registry only)
	options := PushOptions{
		Registry: PRIVATE_REGISTRY,
		Tag:      registryTag,
	}

	return dockerClient.PushImage(imageTag, options)
}

// generateImageName creates an image name from the manifest
func generateImageName(manifest *models.MinecraftManifest) string {
	// Sanitize the name for use as image name
	name := strings.ToLower(manifest.Name)
	name = strings.ReplaceAll(name, " ", "-")
	name = strings.ReplaceAll(name, "_", "-")

	// Remove any characters that aren't valid in image names
	var result strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			result.WriteRune(r)
		}
	}

	imageName := result.String()
	if imageName == "" {
		imageName = "minecraft-modpack"
	}

	// Add version tag
	version := manifest.Version
	if version == "" {
		version = "latest"
	}

	return fmt.Sprintf("%s:%s", imageName, version)
}

// buildImageWithDocker builds an image using the Docker API
func (c *Client) buildImageWithDocker(contextDir, imageName string, metadata map[string]string, devMode bool) (string, error) {
	// FAIL FAST: Validate required parameters
	if contextDir == "" {
		return "", fmt.Errorf("FATAL: context directory cannot be empty")
	}
	if imageName == "" {
		return "", fmt.Errorf("FATAL: image name cannot be empty")
	}

	// FAIL FAST: Ensure context directory exists and is accessible
	if _, err := os.Stat(contextDir); os.IsNotExist(err) {
		return "", fmt.Errorf("FATAL: context directory '%s' does not exist", contextDir)
	}

	// Prepare the Containerfile
	cfBytes, err := PrepareContainerfile(contextDir, metadata, devMode)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to prepare Containerfile: %w", err)
	}

	// FAIL FAST: Ensure Containerfile was generated successfully
	if len(cfBytes) == 0 {
		return "", fmt.Errorf("FATAL: generated Containerfile is empty")
	}

	// Create a tar archive of the build context
	buildContext, err := c.createBuildContext(contextDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to create build context: %w", err)
	}

	// Convert metadata to BuildArgs format (map[string]*string)
	buildArgs := make(map[string]*string)
	for key, value := range metadata {
		buildArgs[key] = &value
	}

	// Build options for the image
	buildOptions := types.ImageBuildOptions{
		Tags:           []string{imageName},
		Dockerfile:     "Containerfile",
		Remove:         true,
		ForceRemove:    true,
		PullParent:     true,
		SuppressOutput: false,
		BuildArgs:      buildArgs,
	}

	// Build the image using Docker API
	fmt.Println("Building image...")
	buildResponse, err := c.client.ImageBuild(c.ctx, buildContext, buildOptions)
	if err != nil {
		return "", fmt.Errorf("failed to build image with Docker: %w", err)
	}
	defer buildResponse.Body.Close()

	// Process build output quietly but check for errors
	scanner := bufio.NewScanner(buildResponse.Body)
	for scanner.Scan() {
		line := scanner.Text()
		// Only show errors or important messages
		if strings.Contains(line, `"error"`) || strings.Contains(line, `"errorDetail"`) {
			fmt.Println(line)
		}
	}

	// Get the image ID from the built image
	images, err := c.client.ImageList(c.ctx, image.ListOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to list images: %w", err)
	}

	// Find the image we just built
	var imageID string
	for _, img := range images {
		for _, tag := range img.RepoTags {
			if tag == imageName {
				imageID = img.ID
				break
			}
		}
		if imageID != "" {
			break
		}
	}

	if imageID == "" {
		return "", fmt.Errorf("built image not found in image list")
	}

	// Test the image
	fmt.Println("Testing image...")
	if err := c.testImage(imageName); err != nil {
		return "", fmt.Errorf("image test failed: %w", err)
	}
	fmt.Println("Image works!!")

	return imageID, nil
}

// createBuildContext creates a tar archive containing the build context
func (c *Client) createBuildContext(contextDir string, containerfileContent []byte) (io.Reader, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	defer tw.Close()

	// Add the Containerfile to the archive
	containerfileHeader := &tar.Header{
		Name: "Containerfile",
		Mode: 0644,
		Size: int64(len(containerfileContent)),
	}
	if err := tw.WriteHeader(containerfileHeader); err != nil {
		return nil, fmt.Errorf("failed to write Containerfile header: %w", err)
	}
	if _, err := tw.Write(containerfileContent); err != nil {
		return nil, fmt.Errorf("failed to write Containerfile content: %w", err)
	}

	// Walk through the context directory and add files to the archive
	err := filepath.Walk(contextDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip the context directory itself
		if path == contextDir {
			return nil
		}

		// Get relative path
		relPath, err := filepath.Rel(contextDir, path)
		if err != nil {
			return err
		}

		// Skip hidden files and directories
		if strings.HasPrefix(filepath.Base(relPath), ".") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip common build artifacts and temporary files
		skipPatterns := []string{
			"node_modules",
			"tmp",
			"temp",
			".git",
			".github",
			".gitlab",
			"Containerfile", // We already added this
		}
		for _, pattern := range skipPatterns {
			if strings.Contains(relPath, pattern) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}

		// Create tar header
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		// Write header
		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		// If it's a regular file, write its content
		if info.Mode().IsRegular() {
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()

			_, err = io.Copy(tw, file)
			if err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to create build context: %w", err)
	}

	return &buf, nil
}

// testImage starts a container from the image and tests that it works
func (c *Client) testImage(imageName string) error {
	// FAIL FAST: Validate image name
	if imageName == "" {
		return fmt.Errorf("FATAL: cannot test - image name is empty")
	}

	// FAIL FAST: Verify the image exists locally before testing
	_, _, err := c.client.ImageInspectWithRaw(c.ctx, imageName)
	if err != nil {
		return fmt.Errorf("FATAL: image '%s' not found locally - cannot test non-existent image: %w", imageName, err)
	}

	// Create a container from the image
	containerConfig := &container.Config{
		Image: imageName,
		ExposedPorts: map[nat.Port]struct{}{
			"80/tcp": {},
		},
	}

	hostConfig := &container.HostConfig{
		PortBindings: map[nat.Port][]nat.PortBinding{
			"80/tcp": {{HostPort: "0"}}, // Use random available port
		},
		AutoRemove: true, // Automatically remove container when it stops
	}

	// Create the container
	containerResp, err := c.client.ContainerCreate(c.ctx, containerConfig, hostConfig, nil, nil, "")
	if err != nil {
		return fmt.Errorf("FATAL: failed to create test container: %w", err)
	}

	// Start the container
	if err := c.client.ContainerStart(c.ctx, containerResp.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("failed to start test container: %w", err)
	}

	// Give the container a moment to start
	time.Sleep(2 * time.Second)

	// Check if container is running
	containerInfo, err := c.client.ContainerInspect(c.ctx, containerResp.ID)
	if err != nil {
		return fmt.Errorf("failed to inspect test container: %w", err)
	}

	if !containerInfo.State.Running {
		// Get container logs to see what went wrong
		logs, _ := c.client.ContainerLogs(c.ctx, containerResp.ID, container.LogsOptions{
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
		if port == "80/tcp" && len(bindings) > 0 {
			testPort = bindings[0].HostPort
			break
		}
	}

	if testPort == "" {
		return fmt.Errorf("could not find exposed port for test container")
	}

	// Try to make an HTTP request to test the container
	testURL := fmt.Sprintf("http://localhost:%s", testPort)
	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(testURL)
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
	c.client.ContainerStop(c.ctx, containerResp.ID, container.StopOptions{})

	return nil
}
