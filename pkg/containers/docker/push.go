package docker

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"
)

// ImagePusher handles all Docker image pushing operations
type ImagePusher struct {
	client *DockerClient
}

// NewImagePusher creates a new image pusher
func NewImagePusher(dockerClient *DockerClient) *ImagePusher {
	return &ImagePusher{
		client: dockerClient,
	}
}

// PushOptions contains options for pushing an image
type PushOptions struct {
	Registry string
	Username string
	Password string
	Tag      string
}

// PushImage is a public wrapper for pushing images
func PushImage(imageTag string) error {
	// FAIL FAST: Validate image tag
	if imageTag == "" {
		return fmt.Errorf("FATAL: cannot push - image tag is empty")
	}

	// Create Docker client
	dockerClient, err := NewDockerClient()
	if err != nil {
		return fmt.Errorf("FATAL: failed to create Docker client: %w", err)
	}
	defer dockerClient.Close()

	pusher := NewImagePusher(dockerClient)

	// HARDCODED: Generate proper tag for private registry (cannot be changed)
	const PRIVATE_REGISTRY = "localhost:5000"
	registryTag := GenerateImageTag(imageTag, PRIVATE_REGISTRY)

	// FAIL FAST: Verify the image exists locally before attempting to tag/push
	_, err = dockerClient.GetClient().ImageInspect(dockerClient.GetContext(), imageTag)
	if err != nil {
		return fmt.Errorf("FATAL: image '%s' not found locally - cannot push non-existent image: %w", imageTag, err)
	}

	// Tag the image for the registry
	if _, err := dockerClient.GetClient().ImageTag(dockerClient.GetContext(), client.ImageTagOptions{Source: imageTag, Target: registryTag}); err != nil {
		return fmt.Errorf("FATAL: failed to tag image for registry: %w", err)
	}

	// Push with hardcoded options (private registry only)
	options := PushOptions{
		Registry: PRIVATE_REGISTRY,
		Tag:      registryTag,
	}

	return pusher.PushImageToRegistry(imageTag, options)
}

// PushImageToRegistry pushes an image to a registry
func (p *ImagePusher) PushImageToRegistry(imageID string, options PushOptions) error {
	fmt.Println("🚀 Pushing image...")

	// FAIL FAST: Validate required parameters
	if imageID == "" {
		return fmt.Errorf("FATAL: image ID cannot be empty")
	}
	if options.Tag == "" {
		return fmt.Errorf("FATAL: image tag cannot be empty")
	}

	// FAIL FAST: Ensure we're only pushing to the hardcoded private registry
	const PRIVATE_REGISTRY = "localhost:5000"
	if !strings.HasPrefix(options.Tag, PRIVATE_REGISTRY+"/") {
		return fmt.Errorf("FATAL: unauthorized registry - only %s registry is allowed", PRIVATE_REGISTRY)
	}

	// Prepare authentication if credentials are provided
	var authConfig registry.AuthConfig
	if options.Username != "" && options.Password != "" {
		authConfig = registry.AuthConfig{
			Username: options.Username,
			Password: options.Password,
		}
	}

	// Encode auth config
	//gosec:disable G117 -- the registry API expects the credentials in this header
	authBytes, err := json.Marshal(authConfig)
	if err != nil {
		return fmt.Errorf("failed to marshal auth config: %w", err)
	}
	authStr := base64.URLEncoding.EncodeToString(authBytes)

	// Push the image - this will fail if registry doesn't exist (which is correct behavior)
	pushResponse, err := p.client.GetClient().ImagePush(p.client.GetContext(), options.Tag, client.ImagePushOptions{
		RegistryAuth: authStr,
	})
	if err != nil {
		return fmt.Errorf("FATAL: failed to push image to registry: %w", err)
	}
	defer pushResponse.Close()

	// Read the push output (suppress verbose output, just show progress)
	fmt.Println("📤 Uploading layers...")

	// Read through the output to ensure push completes
	// This will actually read the response and detect any errors
	buf := make([]byte, 1024)
	var response strings.Builder
	for {
		n, err := pushResponse.Read(buf)
		if n > 0 {
			response.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("FATAL: failed to read push response: %w", err)
		}
	}

	// Check if the response contains error messages
	responseStr := response.String()
	if strings.Contains(responseStr, "error") || strings.Contains(responseStr, "denied") ||
		strings.Contains(responseStr, "unauthorized") || strings.Contains(responseStr, "not found") ||
		strings.Contains(responseStr, "no such host") {
		return fmt.Errorf("FATAL: push failed - registry not accessible or authentication failed: %s", responseStr)
	}

	fmt.Println("✅ Image pushed successfully!")
	return nil
}

// GenerateImageTag creates a proper image tag for pushing
func GenerateImageTag(imageName, _ string) string {
	// HARDCODED: Private registry - cannot be changed in releases
	const PRIVATE_REGISTRY = "localhost:5000"

	// Security: Use only the hardcoded private registry
	registry := PRIVATE_REGISTRY

	// Remove any existing registry prefix from imageName
	parts := strings.Split(imageName, "/")
	if len(parts) > 1 && strings.Contains(parts[0], ".") {
		// Remove existing registry
		imageName = strings.Join(parts[1:], "/")
	}

	return fmt.Sprintf("%s/%s", registry, imageName)
}

// TagImageForRegistry tags an image for a specific registry
func (p *ImagePusher) TagImageForRegistry(sourceTag, targetTag string) error {
	_, err := p.client.GetClient().ImageTag(p.client.GetContext(), client.ImageTagOptions{Source: sourceTag, Target: targetTag})
	return err
}

// ValidateImageExists checks if an image exists locally before operations
func (p *ImagePusher) ValidateImageExists(imageTag string) error {
	_, err := p.client.GetClient().ImageInspect(p.client.GetContext(), imageTag)
	if err != nil {
		return fmt.Errorf("image '%s' not found locally: %w", imageTag, err)
	}
	return nil
}
