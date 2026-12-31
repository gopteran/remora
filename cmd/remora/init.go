package remora

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/daemon/filesystem"
	"github.com/gopteran/remora/pkg/config"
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
			// Initialize logger
			logger, err := logging.NewLogger(config.LogConfig{Level: "info"})
			if err != nil {
				return fmt.Errorf("failed to initialize logger: %w", err)
			}

			force, _ := cmd.Flags().GetBool("force")

			if err := checkRoot(); err != nil {
				logger.Error().Err(err).Msg("Root check failed")
				return err
			}

			if force {
				logger.Warn().Msg("Force initialization enabled")
			}

			if err := initializeFilesystem(logger); err != nil {
				return err
			}

			if err := createConfigFile(logger, force); err != nil {
				return err
			}

			logger.Info().Msg("Remora initialization completed successfully")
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
func initializeFilesystem(logger *logging.Logger) error {
	if err := filesystem.Init(logger); err != nil {
		logger.Error().Err(err).Msg("Failed to initialize filesystem")
		return err
	}
	logger.Info().Msg("Filesystem initialized")
	return nil
}

// createConfigFile creates the boilerplate config.yaml in the correct location.
func createConfigFile(logger *logging.Logger, force bool) error {
	configFilePath := filepath.Join(filesystem.ConfigDir, "config.yaml")

	// Skip if already exists and not forcing
	if _, err := os.Stat(configFilePath); err == nil && !force {
		logger.Warn().Msg("config.yaml already exists (use --force to overwrite)")
		return nil
	}

	content, err := boilerplates.GetFile("config.yaml")
	if err != nil {
		logger.Error().Err(err).Msg("Failed to read boilerplate config.yaml")
		return err
	}

	// config.yaml holds API keys, so keep it private to the owner
	if err := os.WriteFile(configFilePath, content, 0o600); err != nil {
		logger.Error().Err(err).Msg("Failed to write config.yaml")
		return err
	}

	logger.Info().Msg("Created config.yaml successfully")
	return nil
}
