package resolver

import (
	"archive/zip"
	"bytes"
	"context"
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

// maxManifestSize caps how much of a zipped manifest.json is unpacked.
const maxManifestSize = 32 << 20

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

	// FAIL FAST: Require CurseForge API key for server pack resolution
	if r.curseForgeClient == nil {
		return nil, fmt.Errorf("FATAL: CurseForge API key is required for server pack resolution. Please configure it in config.yaml or set REMORA_CURSEFORGE_API_KEY environment variable")
	}

	// FAIL FAST: Require server pack metadata in manifest
	if clientManifest.ServerPackFileID == 0 {
		return nil, fmt.Errorf("FATAL: No server pack file ID found in manifest. Run 'remora curseforge [mod-id] [file-id]' to add CurseForge metadata")
	}

	if clientManifest.ModID == 0 {
		return nil, fmt.Errorf("FATAL: No mod ID found in manifest. Run 'remora curseforge [mod-id] [file-id]' to add CurseForge metadata")
	}

	// Fetch server pack from CurseForge API
	fmt.Printf("🔍 Fetching server pack (File ID: %d) from CurseForge API...\n", clientManifest.ServerPackFileID)

	serverManifest, err := r.fetchServerPackFromAPI(clientManifest)
	if err != nil {
		return nil, fmt.Errorf("FATAL: Failed to fetch server pack from CurseForge API: %w", err)
	}

	fmt.Println("✅ Successfully fetched server pack from CurseForge API")
	return serverManifest, nil
}

// fetchServerPackFromAPI fetches the server pack from CurseForge API
func (r *ServerPackResolver) fetchServerPackFromAPI(clientManifest *models.MinecraftManifest) (*models.MinecraftManifest, error) {
	ctx := context.Background()

	// Get server pack file info
	serverFile, err := r.curseForgeClient.GetServerPack(ctx, clientManifest.ModID, clientManifest.ServerPackFileID)
	if err != nil {
		return nil, fmt.Errorf("failed to get server pack info: %w", err)
	}

	// Download the server pack
	serverPackData, err := r.curseForgeClient.DownloadFile(ctx, serverFile.DownloadURL)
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

	//gosec:disable G301 -- downloaded packs contain no secrets
	if err := os.MkdirAll(packDir, 0755); err != nil {
		return fmt.Errorf("failed to create pack directory: %w", err)
	}

	// Save the server pack file
	serverPackPath := filepath.Join(packDir, fileName)
	//gosec:disable G306 -- downloaded packs contain no secrets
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

			manifestData, err := io.ReadAll(io.LimitReader(rc, maxManifestSize+1))
			if err != nil {
				return nil, fmt.Errorf("failed to read manifest.json from zip: %w", err)
			}
			if len(manifestData) > maxManifestSize {
				return nil, fmt.Errorf("manifest.json in server pack is larger than %d bytes", maxManifestSize)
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

// SaveServerManifest saves the resolved server manifest to disk
func (r *ServerPackResolver) SaveServerManifest(manifest *models.MinecraftManifest, contextDir string) error {
	manifestPath := filepath.Join(contextDir, "manifest.server.json")

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal server manifest: %w", err)
	}

	//gosec:disable G306 -- the manifest is a regular project file without secrets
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
	//gosec:disable G304 -- fixed file name inside the directory the user chose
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
