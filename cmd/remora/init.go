package main

import (
	"fmt"
	"os"

	"github.com/gopteran/remora/pkg/config"
	"github.com/spf13/cobra"
)

func createInitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize the Remora configuration",
		Long:  "Initialize the Remora configuration with default values.",
		Run: func(cmd *cobra.Command, args []string) {
			// Use InitiateDefaultConfig
			cfg := config.InitiateDefaultConfig()

			// Optional: allow user to specify path
			path, _ := cmd.Flags().GetString("config")
			if path == "" {
				path = "config.yaml"
			}

			// Save configuration
			if err := config.Save(cfg, path); err != nil {
				cmd.PrintErrf("Failed to save config to %s: %v\n", path, err)
				os.Exit(1)
			}

			fmt.Printf("Default configuration saved to %s\n", path)
		},
	}

	// Add flag to override config path
	cmd.Flags().StringP("config", "c", "", "Path to configuration file")

	return cmd
}
