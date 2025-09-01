package resolver

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gopteran/remora/pkg/client"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
)

// ServerPackResolver handles the resolution of server packs from client manifests
type ServerPackResolver struct {
	curseForgeClient *client.CurseForgeClient
	config           *config.Config
}

// NewServerPackResolver creates a new server pack resolver
func NewServerPackResolver(cfg *config.Config) *ServerPackResolver {
	var cfClient *client.CurseForgeClient
	if cfg.CurseForge.APIKey != "" {
		cfClient = client.NewCurseForgeClient(cfg.CurseForge.APIKey)
	}

	return &ServerPackResolver{
		curseForgeClient: cfClient,
		config:           cfg,
	}
}

// ResolveServerManifest resolves a server manifest from a client manifest
func (r *ServerPackResolver) ResolveServerManifest(clientManifest *models.MinecraftManifest, contextDir string) (*models.MinecraftManifest, error) {
	// If it's already a server pack, return as-is
	if clientManifest.IsServerPack {
		fmt.Println("✅ Manifest is already a server pack")
		return clientManifest, nil
	}

	// Try to fetch server pack from CurseForge API
	if r.curseForgeClient != nil && clientManifest.ServerPackFileID != 0 && clientManifest.ModID != 0 {
		fmt.Printf("🔍 Fetching server pack (File ID: %d) from CurseForge API...\n", clientManifest.ServerPackFileID)

		serverManifest, err := r.fetchServerPackFromAPI(clientManifest)
		if err != nil {
			fmt.Printf("⚠️  Failed to fetch server pack from API: %v\n", err)
			fmt.Println("🔄 Falling back to client-only mod filtering...")
		} else {
			fmt.Println("✅ Successfully fetched server pack from CurseForge API")
			return serverManifest, nil
		}
	} else {
		if r.curseForgeClient == nil {
			fmt.Println("⚠️  CurseForge API key not configured")
		}
		if clientManifest.ServerPackFileID == 0 {
			fmt.Println("⚠️  No server pack file ID found in manifest")
		}
		if clientManifest.ModID == 0 {
			fmt.Println("⚠️  No mod ID found in manifest")
		}
		fmt.Println("🔄 Using client-only mod filtering...")
	}

	// Fallback: Filter client-only mods
	return r.filterClientOnlyMods(clientManifest), nil
}

// fetchServerPackFromAPI fetches the server pack from CurseForge API
func (r *ServerPackResolver) fetchServerPackFromAPI(clientManifest *models.MinecraftManifest) (*models.MinecraftManifest, error) {
	// Get server pack file info
	serverFile, err := r.curseForgeClient.GetServerPack(clientManifest.ModID, clientManifest.ServerPackFileID)
	if err != nil {
		return nil, fmt.Errorf("failed to get server pack info: %w", err)
	}

	// Download the server pack
	serverPackData, err := r.curseForgeClient.DownloadFile(serverFile.DownloadURL)
	if err != nil {
		return nil, fmt.Errorf("failed to download server pack: %w", err)
	}

	// Save server pack to configured directory if specified
	if r.config.CurseForge.Directory != "" {
		if err := r.saveServerPackFile(serverPackData, serverFile.FileName, clientManifest); err != nil {
			fmt.Printf("⚠️  Warning: failed to save server pack file: %v\n", err)
		}
	}

	// Extract manifest.json from the server pack zip
	serverManifest, err := r.extractManifestFromZip(serverPackData)
	if err != nil {
		return nil, fmt.Errorf("failed to extract manifest from server pack: %w", err)
	}

	// Mark as server pack and add metadata
	serverManifest.IsServerPack = true
	serverManifest.ModID = clientManifest.ModID
	serverManifest.ServerPackFileID = clientManifest.ServerPackFileID

	// Preserve original name and version if server pack doesn't have them
	if serverManifest.Name == "" {
		serverManifest.Name = clientManifest.Name + " (Server)"
	}
	if serverManifest.Version == "" {
		serverManifest.Version = clientManifest.Version
	}

	return serverManifest, nil
}

// saveServerPackFile saves the downloaded server pack to the configured directory
func (r *ServerPackResolver) saveServerPackFile(data []byte, fileName string, manifest *models.MinecraftManifest) error {
	// Create the directory structure: {directory}/{modpack-name}/{version}/
	packDir := filepath.Join(r.config.CurseForge.Directory,
		strings.ReplaceAll(manifest.Name, " ", "-"),
		manifest.Version)

	if err := os.MkdirAll(packDir, 0755); err != nil {
		return fmt.Errorf("failed to create pack directory: %w", err)
	}

	// Save the server pack file
	serverPackPath := filepath.Join(packDir, fileName)
	if err := os.WriteFile(serverPackPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write server pack file: %w", err)
	}

	fmt.Printf("💾 Server pack saved to: %s\n", serverPackPath)
	return nil
}

// extractManifestFromZip extracts manifest.json from a zip file
func (r *ServerPackResolver) extractManifestFromZip(zipData []byte) (*models.MinecraftManifest, error) {
	reader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, fmt.Errorf("failed to read zip file: %w", err)
	}

	// Find manifest.json in the zip
	for _, file := range reader.File {
		if strings.HasSuffix(file.Name, "manifest.json") {
			rc, err := file.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open manifest.json in zip: %w", err)
			}
			defer rc.Close()

			manifestData, err := io.ReadAll(rc)
			if err != nil {
				return nil, fmt.Errorf("failed to read manifest.json from zip: %w", err)
			}

			var manifest models.MinecraftManifest
			if err := json.Unmarshal(manifestData, &manifest); err != nil {
				return nil, fmt.Errorf("failed to parse manifest.json from server pack: %w", err)
			}

			return &manifest, nil
		}
	}

	return nil, fmt.Errorf("manifest.json not found in server pack zip")
}

// filterClientOnlyMods removes client-only mods from the manifest
func (r *ServerPackResolver) filterClientOnlyMods(clientManifest *models.MinecraftManifest) *models.MinecraftManifest {
	// Create a copy of the manifest
	serverManifest := *clientManifest
	serverManifest.IsServerPack = true
	serverManifest.Name = clientManifest.Name + " (Server Filtered)"

	// Known client-only mod project IDs (this is a basic list, could be expanded)
	clientOnlyMods := map[int]bool{
		// JEI (Just Enough Items) - client-only
		238222: true,
		// JourneyMap - client-only
		32274: true,
		// OptiFine - client-only (though not typically in modpack manifests)
		// WAILA/HWYLA - client-only
		253449: true,
		// Inventory Tweaks - client-only
		223094: true,
		// Mouse Tweaks - client-only
		60089: true,
		// AppleSkin - client-only
		248787: true,
		// JEI Integration - client-only
		265917: true,
		// Controlling - client-only
		250398: true,
		// Default Options - client-only
		321696: true,
		// FPS Reducer - client-only
		280294: true,
		// Light Overlay - client-only
		325492: true,
		// Mod Menu - client-only (Fabric)
		308702: true,
		// REI (Roughly Enough Items) - client-only
		310111: true,
		// Roughly Enough Resources - client-only
		325625: true,
		// Xaero's Minimap - client-only
		263420: true,
		// Xaero's World Map - client-only
		317780: true,
	}

	// Filter out client-only mods
	var serverFiles []struct {
		ProjectID int  `json:"projectID"`
		FileID    int  `json:"fileID"`
		Required  bool `json:"required"`
	}

	filteredCount := 0
	for _, file := range clientManifest.Files {
		if !clientOnlyMods[file.ProjectID] {
			serverFiles = append(serverFiles, file)
		} else {
			filteredCount++
		}
	}

	serverManifest.Files = serverFiles

	if filteredCount > 0 {
		fmt.Printf("🔧 Filtered out %d client-only mods\n", filteredCount)
	}

	return &serverManifest
}

// SaveServerManifest saves the resolved server manifest to disk
func (r *ServerPackResolver) SaveServerManifest(manifest *models.MinecraftManifest, contextDir string) error {
	manifestPath := filepath.Join(contextDir, "manifest.server.json")

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal server manifest: %w", err)
	}

	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write server manifest: %w", err)
	}

	fmt.Printf("💾 Server manifest saved to: %s\n", manifestPath)
	return nil
}

// LoadManifestWithServerPackInfo loads a manifest and attempts to detect server pack information
func LoadManifestWithServerPackInfo(contextDir string) (*models.MinecraftManifest, error) {
	manifest, err := models.LoadManifest(contextDir)
	if err != nil {
		return nil, err
	}

	// Try to detect server pack information from CurseForge API response files
	// Check if there's a manifest.json file that looks like a CurseForge API response
	apiResponsePath := filepath.Join(contextDir, "manifest.json")
	if data, err := os.ReadFile(apiResponsePath); err == nil {
		// Try to parse as CurseForge API response
		var apiResponse struct {
			Data []client.CurseForgeFile `json:"data"`
		}

		if json.Unmarshal(data, &apiResponse) == nil && len(apiResponse.Data) > 0 {
			// This looks like a CurseForge API response, extract server pack info
			file := apiResponse.Data[0]
			manifest.IsServerPack = file.IsServerPack
			manifest.ServerPackFileID = file.ServerPackFileID
			manifest.ModID = file.ModID

			fmt.Printf("🔍 Detected CurseForge metadata: ModID=%d, ServerPackFileID=%d, IsServerPack=%v\n",
				manifest.ModID, manifest.ServerPackFileID, manifest.IsServerPack)
		}
	}

	return manifest, nil
}
