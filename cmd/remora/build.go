package remora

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
		Short: "Build a container image from a Minecraft modpack manifest",
		Long: `Build a container image from a Minecraft modpack manifest.

This command reads a manifest.json file from the context directory (or current directory)
and builds a container image using the appropriate Containerfile template. The manifest
provides metadata about the modpack including name, version, and mod information.

The build process:
1. Validates the manifest.json file
2. Resolves server pack (fetches from CurseForge API or filters client-only mods)
3. Generates a Containerfile from templates
4. Builds the container image using Docker
5. Tests the built image

Server Pack Resolution:
• If manifest contains CurseForge metadata and API key is configured, fetches dedicated server pack
• Otherwise filters out known client-only mods from the manifest
• Saves resolved server manifest as manifest.server.json for reference

Examples:
  remora build                    # Build from current directory (auto-resolves server pack)
  remora build ./my-modpack       # Build from specific directory
  remora build --dev              # Build using development/test image`,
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
			pushMode := true

			if contextDir != "" {
				fmt.Printf("🔨 Building container from context: %s\n", contextDir)
			} else {
				fmt.Println("🔨 Building container from current directory")
			}

			if devMode {
				fmt.Println("🧪 Development mode enabled - using test file")
			}

			// Call Docker container build logic with dev mode
			imageTag, err := docker.BuildImageWithDevMode(contextDir, devMode)
			if err != nil {
				return fmt.Errorf("failed to build image: %w", err)
			}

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
