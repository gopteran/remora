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

			// If no provider specified, show interactive menu
			if provider == "" {
				selectedProvider, err := selectProvider()
				if err != nil {
					return fmt.Errorf("failed to select provider: %w", err)
				}
				provider = selectedProvider
			}

			// Get the appropriate provider
			metadataProvider, err := getProvider(provider, cfg)
			if err != nil {
				return fmt.Errorf("failed to initialize provider: %w", err)
			}

			// Validate arguments for the selected provider
			if err := metadataProvider.ValidateArgs(args); err != nil {
				return fmt.Errorf("invalid arguments for %s: %w", metadataProvider.Name(), err)
			}

			fmt.Printf("📡 Fetching metadata from %s...\n", metadataProvider.Name())

			// Fetch metadata from the provider
			metadata, err := metadataProvider.FetchMetadata(args)
			if err != nil {
				return fmt.Errorf("failed to fetch metadata from %s: %w", metadataProvider.Name(), err)
			}

			// Load existing manifest
			manifest, err := models.LoadManifest(contextDir)
			if err != nil {
				return fmt.Errorf("failed to load existing manifest: %w", err)
			}

			// Apply metadata to manifest
			if err := applyMetadataToManifest(manifest, metadata); err != nil {
				return fmt.Errorf("failed to apply metadata to manifest: %w", err)
			}

			fmt.Printf("✨ Enhanced manifest with %s metadata:\n", metadataProvider.Name())
			printMetadataSummary(metadata)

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

	cmd.Flags().StringVarP(&provider, "provider", "p", "", "Metadata provider (curseforge, modrinth)")
	cmd.Flags().String("context", "", "Context directory (default: current directory)")

	return cmd
}

// selectProvider shows an interactive menu to select a provider
func selectProvider() (string, error) {
	providers := getAvailableProviders()

	fmt.Println("📋 Available metadata providers:")
	for i, p := range providers {
		fmt.Printf("  %d. %s - %s\n", i+1, p.name, p.description)
	}

	fmt.Print("\nSelect a provider (1-" + strconv.Itoa(len(providers)) + "): ")

	var choice int
	if _, err := fmt.Scanf("%d", &choice); err != nil {
		return "", fmt.Errorf("invalid input: %w", err)
	}

	if choice < 1 || choice > len(providers) {
		return "", fmt.Errorf("invalid choice: %d", choice)
	}

	return providers[choice-1].name, nil
}

// providerInfo holds basic provider information
type providerInfo struct {
	name        string
	description string
}

// getAvailableProviders returns a list of available providers
func getAvailableProviders() []providerInfo {
	return []providerInfo{
		{"curseforge", "CurseForge modpack platform"},
		{"modrinth", "Modrinth modpack platform"},
	}
}

// getProvider returns the appropriate provider implementation
func getProvider(providerName string, cfg *config.Config) (MetadataProvider, error) {
	switch strings.ToLower(providerName) {
	case "curseforge":
		return NewCurseForgeProvider(cfg)
	case "modrinth":
		return NewModrinthProvider(cfg)
	default:
		return nil, fmt.Errorf("unsupported provider: %s", providerName)
	}
}

// applyMetadataToManifest applies platform metadata to the manifest
func applyMetadataToManifest(manifest *models.MinecraftManifest, metadata *models.PlatformMetadata) error {
	// Apply common metadata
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

	// Store platform-specific metadata
	if manifest.PlatformMetadata == nil {
		manifest.PlatformMetadata = make(map[string]interface{})
	}
	manifest.PlatformMetadata[metadata.Provider] = metadata.RawData

	return nil
}

// printMetadataSummary prints a summary of the fetched metadata
func printMetadataSummary(metadata *models.PlatformMetadata) {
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
}
