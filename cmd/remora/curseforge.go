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
		Use:   "curseforge",
		Short: "CurseForge API utilities",
		Long: `Utilities for working with CurseForge API to fetch modpack information.

This command provides tools to interact with the CurseForge API to fetch
server pack information and enhance your manifest.json files.`,
	}

	cmd.AddCommand(createEnhanceCommand())
	cmd.AddCommand(createFetchCommand())

	return cmd
}

func createEnhanceCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "enhance [mod-id] [file-id]",
		Short: "Enhance manifest.json with CurseForge server pack metadata",
		Long: `Enhance your manifest.json file with CurseForge server pack metadata.

This command fetches information from the CurseForge API and adds server pack
metadata to your existing manifest.json file. This enables automatic server
pack resolution during the build process.

Examples:
  remora curseforge enhance 1298402 6888024    # Enhance with specific mod and file IDs
  remora curseforge enhance --auto              # Try to auto-detect from existing files`,
		Args: cobra.RangeArgs(0, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			autoDetect, _ := cmd.Flags().GetBool("auto")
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
				cfg = config.DefaultConfig()
			}

			if cfg.CurseForge.APIKey == "" {
				return fmt.Errorf("CurseForge API key not configured. Please set it in config.yaml or use REMORA_CURSEFORGE_API_KEY environment variable")
			}

			cfClient := client.NewCurseForgeClient(cfg.CurseForge.APIKey)

			var modID, fileID int

			if autoDetect {
				// Try to auto-detect from existing API response files
				fmt.Println("🔍 Auto-detecting CurseForge metadata...")
				modID, fileID, err = autoDetectCurseForgeIDs(contextDir)
				if err != nil {
					return fmt.Errorf("failed to auto-detect CurseForge IDs: %w", err)
				}
			} else {
				if len(args) != 2 {
					return fmt.Errorf("mod-id and file-id are required when not using --auto")
				}

				modID, err = strconv.Atoi(args[0])
				if err != nil {
					return fmt.Errorf("invalid mod-id: %w", err)
				}

				fileID, err = strconv.Atoi(args[1])
				if err != nil {
					return fmt.Errorf("invalid file-id: %w", err)
				}
			}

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

	cmd.Flags().Bool("auto", false, "Auto-detect CurseForge IDs from existing files")
	cmd.Flags().String("context", "", "Context directory (default: current directory)")

	return cmd
}

func createFetchCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fetch [mod-id] [file-id]",
		Short: "Fetch file information from CurseForge API",
		Long: `Fetch detailed file information from the CurseForge API.

This command retrieves and displays information about a specific file
from the CurseForge API, including server pack availability.

Examples:
  remora curseforge fetch 1298402 6888024    # Fetch info for specific file`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Load configuration
			cfg, err := config.Load("")
			if err != nil {
				cfg = config.DefaultConfig()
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

			fmt.Printf("📡 Fetching information for Mod ID: %d, File ID: %d\n", modID, fileID)

			fileInfo, err := cfClient.GetFile(modID, fileID)
			if err != nil {
				return fmt.Errorf("failed to fetch file information: %w", err)
			}

			// Display file information
			fmt.Printf("\n📦 File Information:\n")
			fmt.Printf("   Display Name: %s\n", fileInfo.DisplayName)
			fmt.Printf("   File Name: %s\n", fileInfo.FileName)
			fmt.Printf("   Game ID: %d\n", fileInfo.GameID)
			fmt.Printf("   Mod ID: %d\n", fileInfo.ModID)
			fmt.Printf("   File ID: %d\n", fileInfo.ID)
			fmt.Printf("   Is Available: %v\n", fileInfo.IsAvailable)
			fmt.Printf("   Is Server Pack: %v\n", fileInfo.IsServerPack)
			fmt.Printf("   Server Pack File ID: %d\n", fileInfo.ServerPackFileID)
			fmt.Printf("   Release Type: %d\n", fileInfo.ReleaseType)
			fmt.Printf("   File Status: %d\n", fileInfo.FileStatus)
			fmt.Printf("   Download URL: %s\n", fileInfo.DownloadURL)
			fmt.Printf("   Game Versions: %v\n", fileInfo.GameVersions)
			fmt.Printf("   File Size: %d bytes\n", fileInfo.FileLength)
			fmt.Printf("   Download Count: %d\n", fileInfo.DownloadCount)

			return nil
		},
	}

	return cmd
}

// autoDetectCurseForgeIDs tries to detect CurseForge IDs from existing files
func autoDetectCurseForgeIDs(contextDir string) (modID, fileID int, err error) {
	// Check for CurseForge API response file
	apiResponsePath := filepath.Join(contextDir, "manifest.json")
	if data, readErr := os.ReadFile(apiResponsePath); readErr == nil {
		var apiResponse struct {
			Data []client.CurseForgeFile `json:"data"`
		}

		if json.Unmarshal(data, &apiResponse) == nil && len(apiResponse.Data) > 0 {
			file := apiResponse.Data[0]
			return file.ModID, file.ID, nil
		}
	}

	// Check for example.jsonc file
	examplePath := filepath.Join(contextDir, "example.jsonc")
	if data, readErr := os.ReadFile(examplePath); readErr == nil {
		var apiResponse struct {
			Data []client.CurseForgeFile `json:"data"`
		}

		if json.Unmarshal(data, &apiResponse) == nil && len(apiResponse.Data) > 0 {
			file := apiResponse.Data[0]
			return file.ModID, file.ID, nil
		}
	}

	return 0, 0, fmt.Errorf("could not auto-detect CurseForge IDs from existing files")
}
