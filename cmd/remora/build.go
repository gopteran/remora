package remora

import (
	"fmt"

	"github.com/gopteran/remora/pkg/containers/podman"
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
		Args:              cobra.ExactArgs(1), // requires 1 arg (context dir)
		RunE: func(cmd *cobra.Command, args []string) error {
			contextDir := args[0]
			fmt.Printf("🔨 Building container from context: %s\n", contextDir)

			// Call your container build logic
			if err := podman.BuildImage(contextDir); err != nil {
				return fmt.Errorf("failed to build image: %w", err)
			}

			fmt.Println("✅ Build completed successfully")
			return nil
		},
	}

	// Add flags here if needed, e.g.:
	// cmd.Flags().String("file", "Containerfile", "Name of the Containerfile")

	return cmd
}
