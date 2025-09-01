package docker

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
	"github.com/gopteran/remora/pkg/resolver"
	"github.com/moby/moby/api/types/build"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
)

// ImageBuilder handles all Docker image building operations
type ImageBuilder struct {
	client *DockerClient
}

// NewImageBuilder creates a new image builder
func NewImageBuilder(dockerClient *DockerClient) *ImageBuilder {
	return &ImageBuilder{
		client: dockerClient,
	}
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

	dockerClient, err := NewDockerClient()
	if err != nil {
		return "", fmt.Errorf("failed to create Docker client: %w", err)
	}
	defer dockerClient.Close()

	builder := NewImageBuilder(dockerClient)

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

	// Load manifest from the context directory with server pack detection
	manifest, err := resolver.LoadManifestWithServerPackInfo(contextDir)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to load manifest.json - ensure project has valid manifest: %w", err)
	}

	// Resolve server manifest if needed
	fmt.Println("🔍 Checking if server pack resolution is needed...")
	serverPackResolver := resolver.NewServerPackResolver(cfg)
	serverManifest, err := serverPackResolver.ResolveServerManifest(manifest, contextDir)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to resolve server manifest: %w", err)
	}

	// Save the resolved server manifest for reference
	if !serverManifest.IsServerPack || serverManifest != manifest {
		if err := serverPackResolver.SaveServerManifest(serverManifest, contextDir); err != nil {
			fmt.Printf("⚠️  Warning: failed to save server manifest: %v\n", err)
		}
	}

	// Use the resolved server manifest for building
	manifest = serverManifest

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
	imageName := GenerateImageName(manifest)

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
	imageID, err := builder.BuildImageWithDocker(contextDir, imageName, metadataMap, finalDevMode)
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
	tester := NewImageTester(dockerClient)
	if err := tester.TestImage(imageName); err != nil {
		return "", fmt.Errorf("image test failed: %w", err)
	}

	fmt.Println("✅ Image works!")

	// Return the image name for potential pushing
	return imageName, nil
}

// PrepareContainerfile renders a Containerfile from a template and metadata
func (b *ImageBuilder) PrepareContainerfile(topDir string, metadata map[string]string, devMode bool) ([]byte, error) {
	if topDir == "" {
		return nil, fmt.Errorf("template directory cannot be empty")
	}

	templateName := "Containerfile"
	if devMode {
		templateName = "Containerfile.test"
	}

	data, err := boilerplates.GetFile(templateName)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s template: %w", templateName, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s template is empty", templateName)
	}

	metadata["TopDir"] = topDir

	tmpl, err := template.New("Containerfile").Funcs(template.FuncMap{
		"default": func(defaultVal, actualVal string) string {
			if actualVal == "" {
				return defaultVal
			}
			return actualVal
		},
	}).Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse Containerfile template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, metadata); err != nil {
		return nil, fmt.Errorf("failed to render Containerfile: %w", err)
	}

	return buf.Bytes(), nil
}

// BuildImageWithDocker builds an image using the Docker API
func (b *ImageBuilder) BuildImageWithDocker(contextDir, imageName string, metadata map[string]string, devMode bool) (string, error) {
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
	cfBytes, err := b.PrepareContainerfile(contextDir, metadata, devMode)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to prepare Containerfile: %w", err)
	}

	// FAIL FAST: Ensure Containerfile was generated successfully
	if len(cfBytes) == 0 {
		return "", fmt.Errorf("FATAL: generated Containerfile is empty")
	}

	// Create a tar archive of the build context
	buildContext, err := b.CreateBuildContext(contextDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to create build context: %w", err)
	}

	// Convert metadata to BuildArgs format (map[string]*string)
	buildArgs := make(map[string]*string)
	for key, value := range metadata {
		buildArgs[key] = &value
	}

	// Build options for the image
	buildOptions := build.ImageBuildOptions{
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
	buildResponse, err := b.client.GetClient().ImageBuild(b.client.GetContext(), buildContext, buildOptions)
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
	images, err := b.client.GetClient().ImageList(b.client.GetContext(), image.ListOptions{})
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

	return imageID, nil
}

// CreateBuildContext creates a tar archive containing the build context
func (b *ImageBuilder) CreateBuildContext(contextDir string, containerfileContent []byte) (io.Reader, error) {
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
			//gosec:disable G304 // Path comes from filepath.Walk, already validated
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

// GenerateImageName creates an image name from the manifest
func GenerateImageName(manifest *models.MinecraftManifest) string {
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

// BuildImageWithEngine builds a Docker image from templates + metadata (backward compatibility)
func BuildImageWithEngine(ctx context.Context, dockerClient *client.Client, topDir, imageName string, metadata map[string]string, devMode bool) (string, error) {
	// Create a DockerClient wrapper from the raw client
	dockerClientWrapper := &DockerClient{
		ctx:    ctx,
		client: dockerClient,
	}

	builder := NewImageBuilder(dockerClientWrapper)

	cfBytes, err := builder.PrepareContainerfile(topDir, metadata, devMode)
	if err != nil {
		return "", err
	}

	buildContext, err := builder.CreateBuildContext(topDir, cfBytes)
	if err != nil {
		return "", fmt.Errorf("failed to create build context: %w", err)
	}

	buildOpts := build.ImageBuildOptions{
		Tags:        []string{imageName},
		Dockerfile:  "Containerfile",
		Remove:      true,
		ForceRemove: true,
		PullParent:  true,
	}

	buildResp, err := dockerClient.ImageBuild(ctx, buildContext, buildOpts)
	if err != nil {
		return "", fmt.Errorf("failed to build image: %w", err)
	}
	defer buildResp.Body.Close()

	// TODO: parse build output properly instead of just discarding
	_, _ = buildResp.Body.Read(make([]byte, 1024))

	images, err := dockerClient.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to list images: %w", err)
	}

	for _, img := range images {
		for _, tag := range img.RepoTags {
			if tag == imageName {
				return img.ID, nil
			}
		}
	}

	return "", fmt.Errorf("built image not found for tag %q", imageName)
}

// PrepareContainerfile renders a Containerfile from a template and metadata (backward compatibility)
func PrepareContainerfile(topDir string, metadata map[string]string, devMode bool) ([]byte, error) {
	// Create a temporary builder to use the method
	builder := &ImageBuilder{}
	return builder.PrepareContainerfile(topDir, metadata, devMode)
}
