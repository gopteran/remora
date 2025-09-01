package remora

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func Main() {
	rootCmd := &cobra.Command{
		Use:   "remora",
		Short: "Remora - Container build tool for Minecraft modpacks",
		Long: `Remora is a CLI tool for building and managing container images from Minecraft modpack manifests.

Remora simplifies the process of containerizing Minecraft modpacks by:
• Reading modpack manifests (manifest.json)
• Automatically resolving server packs from client manifests
• Fetching server pack data from CurseForge API
• Generating appropriate Containerfiles for server deployment
• Building OCI-compliant container images
• Managing container lifecycle (list, push, etc.)
• Providing daemon services for automation

Common workflows:
  remora init                           # Initialize configuration
  remora curseforge 1298402 6888024     # Add CurseForge metadata to manifest
  remora build                          # Build and push server image
  remora list images                    # List built images

Server Pack Resolution:
  Remora requires CurseForge API access and metadata to resolve server packs:
  • CurseForge API key must be configured
  • Manifest must contain server pack metadata (added via curseforge command)
  • Fetches official server packs from CurseForge API
  • Ensures containers are suitable for server deployment

For more information about each command, use:
  remora <command> --help`,
	}

	// Add commands
	rootCmd.AddCommand(BuildCommand())
	rootCmd.AddCommand(createInitCommand())
	rootCmd.AddCommand(createListCommand())
	rootCmd.AddCommand(createCurseForgeCommand())
	rootCmd.AddCommand(initDaemonCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
