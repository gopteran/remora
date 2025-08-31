package remora

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/daemon/filesystem"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/spf13/cobra"
)

// createInitCommand builds the Cobra command for `remora init`.
func createInitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize Remora project NEEDS ROOT",
		Long:  "Initialize the Remora project structure and configuration files, including systemd service files and more",
		RunE: func(cmd *cobra.Command, args []string) error {
			force, _ := cmd.Flags().GetBool("force")

			if err := checkRoot(); err != nil {
				logging.LoggerInstance.Error(err.Error())
				return err
			}

			if force {
				logging.LoggerInstance.Warn("Force initialization enabled")
			}

			if err := initializeFilesystem(); err != nil {
				return err
			}

			if err := createConfigFile(force); err != nil {
				return err
			}

			logging.LoggerInstance.Info("Remora initialization completed successfully")
			return nil
		},
	}

	cmd.Flags().BoolP("force", "f", false, "Overwrite existing files")
	return cmd
}

// checkRoot ensures the command is run as root.
func checkRoot() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("this command must be run as root")
	}
	return nil
}

// initializeFilesystem sets up the Remora filesystem structure.
func initializeFilesystem() error {
	if err := filesystem.Init(); err != nil {
		logging.LoggerInstance.Error("Failed to initialize filesystem: " + err.Error())
		return err
	}
	logging.LoggerInstance.Info("Filesystem initialized")
	return nil
}

// createConfigFile creates the boilerplate config.yml in the correct location.
func createConfigFile(force bool) error {
	configFilePath := filepath.Join(filesystem.ConfigDir, "config.yml")

	// Skip if already exists and not forcing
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
}
