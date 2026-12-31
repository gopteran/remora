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
	_, err := BuildDevImage(contextDir, false)
	return err
}

// BuildDevImage is a wrapper that handles the full build process with dev mode option
func BuildDevImage(contextDir string, devMode bool) (string, error) {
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

	// Load manifest from the context directory
	manifest, err := models.LoadManifest(contextDir)
	if err != nil {
		return "", fmt.Errorf("FATAL: failed to load manifest.json - ensure project has valid manifest: %w", err)
	}

	// Use the manifest directly for building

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
	imageName, err := GenerateImageName(manifest)
	if err != nil {
		return "", fmt.Errorf("failed to generate image name: %w", err)
	}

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

	containerFile := "Containerfile"
	if finalDevMode {
		containerFile = "Containerfile.test"
	}

	fmt.Printf("✅ Successfully built image: %s (ID: %s) using %s\n", imageName, imageID[:12], containerFile)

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

	// Open files through os.Root so a swapped symlink cannot escape the context directory
	root, err := os.OpenRoot(contextDir)
	if err != nil {
		return nil, fmt.Errorf("failed to open context directory: %w", err)
	}
	defer root.Close()

	// Walk through the context directory and add files to the archive
	err = filepath.Walk(contextDir, func(path string, info os.FileInfo, err error) error {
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
			file, err := root.Open(relPath)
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

// GenerateImageName creates a valid Docker image reference from a manifest.
func GenerateImageName(manifest *models.MinecraftManifest) (string, error) {
	if manifest == nil {
		return "", fmt.Errorf("nil manifest")
	}

	repo := sanitizeRepo(manifest.Name)
	tag := sanitizeTag(manifest.Version)

	return fmt.Sprintf("%s:%s", repo, tag), nil
}

// sanitizeRepo normalizes a string into a valid Docker repository component.
// Rules: [a-z0-9]+(?:[._-][a-z0-9]+)*, max 255 chars.
func sanitizeRepo(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "minecraft-modpack"
	}

	var out []rune
	prevSep := true // block leading separators

	isAlnum := func(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') }
	isSep := func(r rune) bool { return r == '.' || r == '_' || r == '-' }

	for _, r := range s {
		switch {
		case isAlnum(r):
			out = append(out, r)
			prevSep = false
		case isSep(r):
			if !prevSep { // collapse consecutive separators
				out = append(out, r)
				prevSep = true
			}
		default:
			if !prevSep {
				out = append(out, '-')
				prevSep = true
			}
		}
	}

	// trim trailing separators
	for len(out) > 0 && (out[len(out)-1] == '.' || out[len(out)-1] == '_' || out[len(out)-1] == '-') {
		out = out[:len(out)-1]
	}

	if len(out) == 0 {
		return "minecraft-modpack"
	}
	if len(out) > 255 {
		out = out[:255]
	}
	return string(out)
}

// sanitizeTag normalizes a string into a valid Docker tag.
// Rules: [A-Za-z0-9_][A-Za-z0-9_.-]{0,127}, defaults to "latest".
func sanitizeTag(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "latest"
	}

	// Strip .zip suffix if present
	if strings.HasSuffix(strings.ToLower(s), ".zip") {
		s = s[:len(s)-4]
	}

	var out []rune
	isAllowed := func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.'
	}
	for _, r := range s {
		if isAllowed(r) {
			out = append(out, r)
		} else {
			out = append(out, '-') // normalize invalid chars
		}
	}

	if len(out) == 0 {
		return "latest"
	}

	// tag must start with alnum or underscore
	first := out[0]
	startOK := (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') ||
		(first >= '0' && first <= '9') || first == '_'
	if !startOK {
		out = append([]rune{'v'}, out...) // prefix with 'v'
	}

	if len(out) > 128 {
		out = out[:128]
	}

	return string(out)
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
