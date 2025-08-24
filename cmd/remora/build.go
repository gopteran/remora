package main

import (
	"fmt"

	"github.com/gopteran/remora/pkg/containers/docker"
	"github.com/spf13/cobra"
)

func BuildCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "build [context]",
		Aliases: []string{"b"},
		SuggestFor: []string{
			"create", "assemble", "buld", "buil", "bld", "buid",
		},
		Short:             "Build a container image",
		Long:              "Build a container image from the specified context directory and Containerfile/Dockerfile.",
		DisableAutoGenTag: true,
		Args:              cobra.MaximumNArgs(1), // accepts 0 or 1 arg (context dir)
		RunE: func(cmd *cobra.Command, args []string) error {
			var contextDir string
			if len(args) > 0 {
				contextDir = args[0]
			} else {
				contextDir = "" // Will use current directory
			}

			// Get flags
			devMode, _ := cmd.Flags().GetBool("dev")
			pushMode, _ := cmd.Flags().GetBool("push")

			if contextDir != "" {
				fmt.Printf("🔨 Building container from context: %s\n", contextDir)
			} else {
				fmt.Println("🔨 Building container from current directory")
			}

			if devMode {
				fmt.Println("🧪 Development mode enabled - using Containerfile.test")
			}

			// Call Docker container build logic with dev mode
			imageTag := docker.BuildImageWithDevMode(contextDir, devMode)
			// if err != nil {
			// 	return fmt.Errorf("failed to build image: %w", err)
			// }

			fmt.Println("✅ Build completed successfully")

			// Push if requested
			if pushMode {
				fmt.Println("📤 Pushing image...")
				if err := docker.PushImage(imageTag); err != nil {
					return fmt.Errorf("failed to push image: %w", err)
				}
				fmt.Println("🚀 Image shared!")
			}
			return nil
		},
	}

	// Add flags
	cmd.Flags().BoolP("dev", "d", false, "Enable development mode (uses Containerfile.test)")
	cmd.Flags().BoolP("push", "p", false, "Push the image after building")

	return cmd
}
