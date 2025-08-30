package remora

import (
	"os"
	"path/filepath"

	"github.com/gopteran/remora/daemon/filesystem"
	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/spf13/cobra"
)

func createInitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize Remora project",
		RunE: func(cmd *cobra.Command, args []string) error {
			force, _ := cmd.Flags().GetBool("force")
			if force {
				logging.LoggerInstance.Warn("Force initialization enabled")
			}

			// Initialize the filesystem
			if err := filesystem.Init(); err != nil {
				logging.LoggerInstance.Error("Failed to initialize filesystem: " + err.Error())
				return err
			}

			// Create the config.yml file in the correct directory
			configFilePath := filepath.Join(filesystem.ConfigDir, "config.yml")

			// Check if file exists already
			if _, err := os.Stat(configFilePath); err == nil && !force {
				logging.LoggerInstance.Warn("config.yml already exists (use --force to overwrite)")
				return nil
			}

			content, err := boilerplates.GetFile("config.yml")
			if err != nil {
				logging.LoggerInstance.Error("Failed to read boilerplate config.yml: " + err.Error())
				return err
			}

			if err := os.WriteFile(configFilePath, content, 0644); err != nil {
				logging.LoggerInstance.Error("Failed to write config.yml: " + err.Error())
				return err
			}

			logging.LoggerInstance.Info("Created config.yml successfully")
			return nil
		},
	}

	cmd.Flags().BoolP("force", "f", false, "Overwrite existing files")
	return cmd
}
