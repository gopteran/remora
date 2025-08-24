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

	// Push the image
	pushResponse, err := c.client.ImagePush(c.ctx, options.Tag, image.PushOptions{
		RegistryAuth: authStr,
	})
	if err != nil {
		return fmt.Errorf("failed to push image: %w", err)
	}
	defer pushResponse.Close()

	// Read the push output (suppress verbose output, just show progress)
	fmt.Println("📤 Uploading layers...")

	// Read through the output to ensure push completes
	_, err = io.Copy(io.Discard, pushResponse)
	if err != nil {
		return fmt.Errorf("failed to read push response: %w", err)
	}

	fmt.Println("✅ Image pushed successfully!")
	return nil
}

// GenerateImageTag creates a proper image tag for pushing
func GenerateImageTag(imageName, registry string) string {
	registry = "gopteran" // ONLY registry

	// Remove any existing registry prefix from imageName
	parts := strings.Split(imageName, "/")
	if len(parts) > 1 && strings.Contains(parts[0], ".") {
		// Remove existing registry
		imageName = strings.Join(parts[1:], "/")
	}

	return fmt.Sprintf("%s/%s", registry, imageName)
}
