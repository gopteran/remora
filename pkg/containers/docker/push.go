package docker

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/registry"
)

// PushOptions contains options for pushing an image
type PushOptions struct {
	Registry string
	Username string
	Password string
	Tag      string
}

// PushImage pushes an image to a registry
func (c *Client) PushImage(imageID string, options PushOptions) error {
	fmt.Println("🚀 Pushing image...")

	// FAIL FAST: Validate required parameters
	if imageID == "" {
		return fmt.Errorf("FATAL: image ID cannot be empty")
	}
	if options.Tag == "" {
		return fmt.Errorf("FATAL: image tag cannot be empty")
	}

	// FAIL FAST: Ensure we're only pushing to the hardcoded private registry
	const PRIVATE_REGISTRY = "registry.gopteran.dev"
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
	authBytes, err := json.Marshal(authConfig)
	if err != nil {
		return fmt.Errorf("failed to marshal auth config: %w", err)
	}
	authStr := base64.URLEncoding.EncodeToString(authBytes)

	// Push the image - this will fail if registry doesn't exist (which is correct behavior)
	pushResponse, err := c.client.ImagePush(c.ctx, options.Tag, image.PushOptions{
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
		return fmt.Errorf("FATAL: push failed - registry not accessible (registry.gopteran.dev not yet configured)")
	}

	fmt.Println("✅ Image pushed successfully!")
	return nil
}

// GenerateImageTag creates a proper image tag for pushing
func GenerateImageTag(imageName, _ string) string {
	// HARDCODED: Private registry - cannot be changed in releases
	const PRIVATE_REGISTRY = "registry.gopteran.dev"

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
