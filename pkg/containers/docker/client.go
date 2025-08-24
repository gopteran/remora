package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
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
	return BuildImageWithDevMode(contextDir, false)
}

// BuildImageWithDevMode is a wrapper that handles the full build process with dev mode option
func BuildImageWithDevMode(contextDir string, devMode bool) error {
	// Use current directory if contextDir is empty
	if contextDir == "" {
		var err error
		contextDir, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
	}

	dockerClient, err := NewClient()
	if err != nil {
		return fmt.Errorf("failed to create Docker client: %w", err)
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
		return fmt.Errorf("failed to resolve context directory path: %w", err)
	}

	// Load manifest from the context directory
	manifest, err := models.LoadManifest(contextDir)
	if err != nil {
		return fmt.Errorf("failed to load manifest: %w", err)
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
		return fmt.Errorf("failed to build image: %w", err)
	}

	containerfileType := "Containerfile"
	if finalDevMode {
		containerfileType = "Containerfile.test"
	}

	fmt.Printf("✅ Successfully built image: %s (ID: %s) using %s\n", imageName, imageID, containerfileType)
	return nil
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
	// Prepare the Containerfile
	cfBytes, err := PrepareContainerfile(contextDir, metadata, devMode)
	if err != nil {
		return "", fmt.Errorf("failed to prepare Containerfile: %w", err)
	}

	// Create a tar archive of the build context
	buildContext, err := c.createBuildContext(contextDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("failed to create build context: %w", err)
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
	buildResponse, err := c.client.ImageBuild(c.ctx, buildContext, buildOptions)
	if err != nil {
		return "", fmt.Errorf("failed to build image with Docker: %w", err)
	}
	defer buildResponse.Body.Close()

	// Read the build output
	buildOutput, err := io.ReadAll(buildResponse.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read build output: %w", err)
	}

	// Print build output for debugging
	fmt.Print(string(buildOutput))

	// Get the image ID from the built image
	images, err := c.client.ImageList(c.ctx, image.ListOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to list images: %w", err)
	}

	// Find the image we just built
	for _, img := range images {
		for _, tag := range img.RepoTags {
			if tag == imageName {
				return img.ID, nil
			}
		}
	}

	return "", fmt.Errorf("built image not found in image list")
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
