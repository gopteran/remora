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
• Generating appropriate Containerfiles
• Building OCI-compliant container images
• Managing container lifecycle (list, push, etc.)
• Providing daemon services for automation

Common workflows:
  remora init                     # Initialize configuration
  remora build                    # Build image from manifest
  remora list images              # List built images
  remora push my-modpack:latest   # Push to registry

For more information about each command, use:
  remora <command> --help`,
	}

	// Add commands
	rootCmd.AddCommand(BuildCommand())
	rootCmd.AddCommand(createInitCommand())
	rootCmd.AddCommand(createListCommand())
	rootCmd.AddCommand(initDaemonCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
