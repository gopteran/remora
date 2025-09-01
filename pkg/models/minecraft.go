package models

// Minecraft specific structures and functions
import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MinecraftManifest represents a Minecraft modpack manifest.json structure
type MinecraftManifest struct {
	ManifestType    string `json:"manifestType"`
	ManifestVersion int    `json:"manifestVersion"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Author          string `json:"author,omitempty"`
	Description     string `json:"description,omitempty"`

	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`

	Files []struct {
		ProjectID int  `json:"projectID"`
		FileID    int  `json:"fileID"`
		Required  bool `json:"required"`
	} `json:"files"`

	Overrides string `json:"overrides,omitempty"`

	// Server pack information (from various platforms)
	IsServerPack     bool `json:"isServerPack,omitempty"`
	ServerPackFileID int  `json:"serverPackFileId,omitempty"`
	ModID            int  `json:"modId,omitempty"` // Platform-specific mod ID

	// Platform-specific metadata storage
	PlatformMetadata map[string]interface{} `json:"platformMetadata,omitempty"`
}

// ContainerMetadata represents the metadata needed for container building
type ContainerMetadata struct {
	Game           string
	ModId          string
	Runtime        string
	PackageName    string
	PackageVersion string
	DownloadUrl    string
	GameVersion    string
	Author         string
	Description    string
}

// LoadManifest loads and parses a manifest.json file from the given directory
func LoadManifest(contextDir string) (*MinecraftManifest, error) {
	// Validate context directory to prevent path traversal
	cleanDir := filepath.Clean(contextDir)
	if strings.Contains(cleanDir, "..") {
		return nil, fmt.Errorf("path traversal detected in context directory: %s", contextDir)
	}

	manifestPath := filepath.Join(cleanDir, "manifest.json")

	// Check if manifest.json exists
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("manifest.json not found in directory: %s", cleanDir)
	}

	// Read the manifest file
	//gosec:disable G304 // Path is validated above
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read manifest.json: %w", err)
	}

	// Parse the JSON
	var manifest MinecraftManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse manifest.json: %w", err)
	}

	return &manifest, nil
}

// ToContainerMetadata converts a MinecraftManifest to ContainerMetadata for template rendering
func (m *MinecraftManifest) ToContainerMetadata() *ContainerMetadata {
	metadata := &ContainerMetadata{
		Game:           "minecraft",
		PackageName:    m.Name,
		PackageVersion: m.Version,
		GameVersion:    m.Minecraft.Version,
		Author:         m.Author,
		Description:    m.Description,
	}

	// Determine runtime based on mod loaders
	if len(m.Minecraft.ModLoaders) > 0 {
		modLoader := m.Minecraft.ModLoaders[0].ID
		switch {
		case modLoader == "forge":
			metadata.Runtime = "java-17" // Default for Forge
		case modLoader == "neoforge":
			metadata.Runtime = "java-21" // NeoForge typically uses Java 21
		case modLoader == "fabric":
			metadata.Runtime = "java-17" // Default for Fabric
		case modLoader == "quilt":
			metadata.Runtime = "java-17" // Default for Quilt
		default:
			metadata.Runtime = "java-17" // Safe default
		}
	} else {
		metadata.Runtime = "java-17" // Default runtime
	}

	// Generate ModId from name (sanitized)
	metadata.ModId = sanitizeModId(m.Name)

	// For now, we don't have a download URL in the manifest
	// This could be populated from CurseForge API or other sources later
	metadata.DownloadUrl = ""

	return metadata
}

// sanitizeModId creates a valid mod ID from a name
func sanitizeModId(name string) string {
	// Simple sanitization - replace spaces and special chars with underscores
	// and convert to lowercase
	result := ""
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			result += string(r)
		} else if r == ' ' || r == '-' || r == '.' {
			result += "_"
		}
	}

	// Convert to lowercase and limit length
	result = strings.ToLower(result)
	if len(result) > 50 {
		result = result[:50]
	}

	return result
}

// PlatformMetadata represents generic metadata from mod platforms
type PlatformMetadata struct {
	Provider         string      `json:"provider"`                   // Platform name (curseforge, modrinth, etc.)
	ModID            string      `json:"modId"`                      // Platform-specific mod ID
	FileID           string      `json:"fileId,omitempty"`           // Platform-specific file ID
	Name             string      `json:"name,omitempty"`             // Mod/pack name
	Version          string      `json:"version,omitempty"`          // Version string
	IsServerPack     bool        `json:"isServerPack"`               // Whether this is a server pack
	ServerPackFileID string      `json:"serverPackFileId,omitempty"` // Server pack file ID
	DownloadURL      string      `json:"downloadUrl,omitempty"`      // Direct download URL
	RawData          interface{} `json:"rawData,omitempty"`          // Platform-specific raw data
}
