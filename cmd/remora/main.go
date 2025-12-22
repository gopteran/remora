package remora

import (
	"os"

	"github.com/spf13/cobra"
)

// InitMain initializes and runs the Remora CLI with version information
func InitMain(version, commit, date string) {
	SetVersionInfo(version, commit, date)
	Main()
}

func getVersionString() string {
	return versionInfo.Version
}

func Main() {
	cmd := &cobra.Command{
		Use:     "remora",
		Version: getVersionString(),
		Short:   "Remora - Container build tool for Minecraft modpacks",
		Long: `Remora is a CLI tool for building and managing container images from Minecraft modpack manifests.

Remora simplifies the process of containerizing Minecraft modpacks by:
• Reading modpack manifests (manifest.json)
• Automatically resolving server packs from client manifests
• Fetching server pack data from multiple platforms (CurseForge, Modrinth, etc.)
• Generating appropriate Containerfiles for server deployment
• Building OCI-compliant container images
• Managing container lifecycle (list, push, etc.)
• Providing daemon services for automation

Common workflows:
  remora init                           # Initialize configuration
  remora fetch --provider curseforge 1298402 6888024     # Fetch CurseForge data
  remora fetch --provider modrinth abc123                # Fetch Modrinth data
  remora fetch                          # Interactive provider selection
  remora build                          # Build and push server image
  remora list images                    # List built images
  remora version                        # Show version information

Server Pack Resolution:
  Remora can fetch metadata from various mod platforms to resolve server packs:
  • CurseForge: Requires API key configuration
  • Modrinth: Requires API key configuration (uses staging API for development/dry-run)
  • Manifest must contain server pack metadata (added via fetch command)
  • Fetches official server packs from supported platforms
  • Ensures containers are suitable for server deployment

For more information about each command, use:
  remora <command> --help`,
	}

	// Add commands
	cmd.AddCommand(BuildCommand())
	cmd.AddCommand(createInitCommand())
	cmd.AddCommand(createListCommand())
	cmd.AddCommand(createFetchCommand())
	cmd.AddCommand(initDaemonCmd())
	cmd.AddCommand(createVersionCommand())

	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
