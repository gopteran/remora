package remora

import (
	"fmt"

	"github.com/spf13/cobra"
)

// VersionInfo holds version details (will be populated from main)
type VersionInfo struct {
	Version string
	Commit  string
	Date    string
}

// versionInfo is the global version info (set by Main function)
var versionInfo = VersionInfo{
	Version: "dev",
	Commit:  "unknown",
	Date:    "unknown",
}

// SetVersionInfo allows the main package to set version information
func SetVersionInfo(version, commit, date string) {
	versionInfo.Version = version
	versionInfo.Commit = commit
	versionInfo.Date = date
}

func createVersionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Show Remora version information",
		Long: `Display version information for Remora, including the built version,
git commit hash, and build date.

This is useful for debugging and ensuring you're running the expected version.`,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Remora %s\n", versionInfo.Version)
			fmt.Printf("Commit: %s\n", versionInfo.Commit)
			fmt.Printf("Built:  %s\n", versionInfo.Date)
		},
	}
	return cmd
}
