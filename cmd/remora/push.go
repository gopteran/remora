package main

import (
	"fmt"

	"github.com/gopteran/remora/pkg/containers/docker"
	"github.com/spf13/cobra"
)

func createPushCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "push [image]",
		Short: "Push container image to private registry",
		Long:  "Push a container image to the configured private registry (registry.gopteran.dev).",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var imageName string

			if len(args) > 0 {
				imageName = args[0]
			} else {
				// If no image specified, try to determine from current directory
				return fmt.Errorf("image name is required. Usage: remora push <image-name>")
			}

			fmt.Printf("📤 Pushing image to private registry: %s\n", imageName)

			// Use the existing PushImage function that handles the private registry
			if err := docker.PushImage(imageName); err != nil {
				return fmt.Errorf("failed to push image: %w", err)
			}

			return nil
		},
	}

	return cmd
}
