package remora

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
)

// MetadataProvider represents a mod platform provider
type MetadataProvider interface {
	Name() string
	Description() string
	ValidateArgs(args []string) error
	FetchMetadata(args []string) (*models.PlatformMetadata, error)
	RequiresAPIKey() bool
}

// createFetchCommand creates the generic fetch command
func createFetchCommand() *cobra.Command {
	var provider string

	cmd := &cobra.Command{
		Use:   "fetch [args...]",
		Short: "Fetch platform data and enhance manifest.json",
		Long: `Fetch mod platform data and enhance your manifest.json file.

This command fetches information from various mod platforms (CurseForge, Modrinth, etc.)
and adds the necessary metadata to enable automatic server pack resolution during builds.

Examples:
  remora fetch --provider curseforge 1298402 6888024    # Fetch CurseForge data
  remora fetch --provider modrinth abc123               # Fetch Modrinth data
  remora fetch                                          # Interactive provider selection`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Usage is shown by default; suppress for non-argument errors below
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

			// Inline provider selection
			if provider == "" {
				providers := []struct{ name, description string }{
					{"curseforge", "CurseForge modpack platform"},
					{"modrinth", "Modrinth modpack platform"},
				}
				items := make([]string, len(providers))
				for i, p := range providers {
					items[i] = fmt.Sprintf("%s - %s", p.name, p.description)
				}
				prompt := promptui.Select{
					Label: "Select a metadata provider",
					Items: items,
				}
				idx, _, err := prompt.Run()
				if err != nil {
					return fmt.Errorf("prompt failed: %w", err)
				}
				provider = providers[idx].name
			}

			// Inline getProvider logic
			var metadataProvider MetadataProvider
			switch strings.ToLower(provider) {
			case "curseforge":
				metadataProvider, err = NewCurseForgeProvider(cfg)
			case "modrinth":
				metadataProvider, err = NewModrinthProvider(cfg)
			default:
				return fmt.Errorf("unsupported provider: %s", provider)
			}
			if err != nil {
				return fmt.Errorf("failed to initialize provider: %w", err)
			}

			// Prompt for missing arguments interactively
			requiredArgs := []string{}
			switch strings.ToLower(provider) {
			case "curseforge":
				requiredArgs = []string{"Project ID", "File ID"}
			case "modrinth":
				requiredArgs = []string{"Project ID"}
			}
			for i := range requiredArgs {
				if len(args) <= i || strings.TrimSpace(args[i]) == "" {
					prompt := promptui.Prompt{
						Label: requiredArgs[i],
						Validate: func(input string) error {
							if strings.TrimSpace(input) == "" {
								return fmt.Errorf("%s is required", requiredArgs[i])
							}
							return nil
						},
					}
					value, err := prompt.Run()
					if err != nil {
						return fmt.Errorf("prompt failed for %s: %w", requiredArgs[i], err)
					}
					// Always set the value at the correct index
					if len(args) > i {
						args[i] = value
					} else {
						// Fill any missing args with empty strings up to i
						for len(args) < i {
							args = append(args, "")
						}
						args = append(args, value)
					}
				}
			}

			// Validate arguments for the selected provider
			if err := metadataProvider.ValidateArgs(args); err != nil {
				return fmt.Errorf("invalid arguments for %s: %w", metadataProvider.Name(), err)
			}

			fmt.Printf("📡 Fetching metadata from %s...\n", metadataProvider.Name())

			// Fetch metadata from the provider
			metadata, err := metadataProvider.FetchMetadata(args)
			if err != nil {
				// Suppress usage for non-argument errors
				cmd.SilenceUsage = true
				return fmt.Errorf("failed to fetch metadata from %s: %w", metadataProvider.Name(), err)
			}

			// Load existing manifest
			manifest, err := models.LoadManifest(contextDir)
			if err != nil {
				return fmt.Errorf("failed to load existing manifest: %w", err)
			}

			// Inline applyMetadataToManifest logic
			if metadata.ModID != "" {
				if modID, err := strconv.Atoi(metadata.ModID); err == nil {
					manifest.ModID = modID
				}
			}
			manifest.IsServerPack = metadata.IsServerPack
			if metadata.ServerPackFileID != "" {
				if serverPackFileID, err := strconv.Atoi(metadata.ServerPackFileID); err == nil {
					manifest.ServerPackFileID = serverPackFileID
				}
			}
			if manifest.PlatformMetadata == nil {
				manifest.PlatformMetadata = make(map[string]interface{})
			}
			manifest.PlatformMetadata[metadata.Provider] = metadata.RawData

			fmt.Printf("✨ Enhanced manifest with %s metadata:\n", metadataProvider.Name())
			// Inline printMetadataSummary logic
			fmt.Printf("   - Provider: %s\n", metadata.Provider)
			if metadata.ModID != "" {
				fmt.Printf("   - Mod ID: %s\n", metadata.ModID)
			}
			fmt.Printf("   - Is Server Pack: %v\n", metadata.IsServerPack)
			if metadata.ServerPackFileID != "" {
				fmt.Printf("   - Server Pack File ID: %s\n", metadata.ServerPackFileID)
			}
			if metadata.Name != "" {
				fmt.Printf("   - Name: %s\n", metadata.Name)
			}
			if metadata.Version != "" {
				fmt.Printf("   - Version: %s\n", metadata.Version)
			}

			// Save enhanced manifest
			manifestPath := filepath.Join(contextDir, "manifest.json")
			data, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return fmt.Errorf("failed to marshal enhanced manifest: %w", err)
			}

			//gosec:disable G306 -- the manifest is a regular project file without secrets
			if err := os.WriteFile(manifestPath, data, 0644); err != nil {
				return fmt.Errorf("failed to save enhanced manifest: %w", err)
			}

			fmt.Printf("💾 Enhanced manifest saved to: %s\n", manifestPath)
			return nil
		},
	}

	cmd.Flags().StringVarP(&provider, "provider", "p", "", "Metadata provider (curseforge, modrinth)")
	cmd.Flags().String("context", "", "Context directory (default: current directory)")

	return cmd
}
