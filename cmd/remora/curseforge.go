package remora

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gopteran/remora/pkg/client"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
	"github.com/spf13/cobra"
)

func createCurseForgeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "curseforge [mod-id] [file-id]",
		Short: "Add CurseForge metadata to manifest.json",
		Long: `Add CurseForge server pack metadata to your manifest.json file.

This command fetches information from the CurseForge API and adds the necessary
metadata to enable automatic server pack resolution during builds.

Examples:
  remora curseforge 1298402 6888024    # Add metadata for specific mod and file IDs`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			contextDir, _ := cmd.Flags().GetString("context")

			if contextDir == "" {
				var err error
				contextDir, err = os.Getwd()
				if err != nil {
					return fmt.Errorf("failed to get current directory: %w", err)
				}
			}

			// Load configuration
			cfg, err := config.Load("")
			if err != nil {
				return fmt.Errorf("failed to load configuration: %w", err)
			}

			if cfg.CurseForge.APIKey == "" {
				return fmt.Errorf("CurseForge API key not configured. Please set it in config.yaml or use REMORA_CURSEFORGE_API_KEY environment variable")
			}

			modID, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid mod-id: %w", err)
			}

			fileID, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("invalid file-id: %w", err)
			}

			cfClient := client.NewCurseForgeClient(cfg.CurseForge.APIKey)

			fmt.Printf("📡 Fetching metadata for Mod ID: %d, File ID: %d\n", modID, fileID)

			// Fetch file information
			fileInfo, err := cfClient.GetFile(modID, fileID)
			if err != nil {
				return fmt.Errorf("failed to fetch file information: %w", err)
			}

			// Load existing manifest
			manifest, err := models.LoadManifest(contextDir)
			if err != nil {
				return fmt.Errorf("failed to load existing manifest: %w", err)
			}

			// Enhance manifest with CurseForge metadata
			manifest.ModID = modID
			manifest.IsServerPack = fileInfo.IsServerPack
			manifest.ServerPackFileID = fileInfo.ServerPackFileID

			fmt.Printf("✨ Enhanced manifest with:\n")
			fmt.Printf("   - Mod ID: %d\n", manifest.ModID)
			fmt.Printf("   - Is Server Pack: %v\n", manifest.IsServerPack)
			fmt.Printf("   - Server Pack File ID: %d\n", manifest.ServerPackFileID)

			// Save enhanced manifest
			manifestPath := filepath.Join(contextDir, "manifest.json")
			data, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return fmt.Errorf("failed to marshal enhanced manifest: %w", err)
			}

			if err := os.WriteFile(manifestPath, data, 0644); err != nil {
				return fmt.Errorf("failed to save enhanced manifest: %w", err)
			}

			fmt.Printf("💾 Enhanced manifest saved to: %s\n", manifestPath)
			return nil
		},
	}

	cmd.Flags().String("context", "", "Context directory (default: current directory)")

	return cmd
}
