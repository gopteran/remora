package remora

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gopteran/remora/pkg/client"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/models"
)

// CurseForgeProvider implements MetadataProvider for CurseForge
type CurseForgeProvider struct {
	client *client.CurseForgeClient
}

// NewCurseForgeProvider creates a new CurseForge provider
func NewCurseForgeProvider(cfg *config.Config) (*CurseForgeProvider, error) {
	if cfg.CurseForge.APIKey == "" {
		return nil, fmt.Errorf("CurseForge API key not configured. Please set it in config.yaml or use REMORA_CURSEFORGE_API_KEY environment variable")
	}

	return &CurseForgeProvider{
		client: client.NewCurseForgeClient(cfg.CurseForge.APIKey),
	}, nil
}

// Name returns the provider name
func (p *CurseForgeProvider) Name() string {
	return "CurseForge"
}

// Description returns the provider description
func (p *CurseForgeProvider) Description() string {
	return "CurseForge modpack platform"
}

// RequiresAPIKey returns whether this provider requires an API key
func (p *CurseForgeProvider) RequiresAPIKey() bool {
	return true
}

// ValidateArgs validates the arguments for CurseForge
func (p *CurseForgeProvider) ValidateArgs(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("CurseForge requires exactly 2 arguments: [mod-id] [file-id]")
	}

	if _, err := strconv.Atoi(args[0]); err != nil {
		return fmt.Errorf("invalid mod-id '%s': must be a number", args[0])
	}

	if _, err := strconv.Atoi(args[1]); err != nil {
		return fmt.Errorf("invalid file-id '%s': must be a number", args[1])
	}

	return nil
}

// FetchMetadata fetches metadata from CurseForge
func (p *CurseForgeProvider) FetchMetadata(args []string) (*models.PlatformMetadata, error) {
	modID, _ := strconv.Atoi(args[0])
	fileID, _ := strconv.Atoi(args[1])

	// Fetch file information
	fileInfo, err := p.client.GetFile(context.Background(), modID, fileID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch file information: %w", err)
	}

	metadata := &models.PlatformMetadata{
		Provider:         "curseforge",
		ModID:            strconv.Itoa(modID),
		FileID:           strconv.Itoa(fileID),
		Name:             fileInfo.DisplayName,
		Version:          fileInfo.FileName,
		IsServerPack:     fileInfo.IsServerPack,
		ServerPackFileID: strconv.Itoa(fileInfo.ServerPackFileID),
		DownloadURL:      fileInfo.DownloadURL,
		RawData:          fileInfo,
	}

	return metadata, nil
}

// ModrinthProvider implements MetadataProvider for Modrinth
type ModrinthProvider struct {
	client *client.ModrinthClient
}

// NewModrinthProvider creates a new Modrinth provider
func NewModrinthProvider(cfg *config.Config) (*ModrinthProvider, error) {
	if cfg.Modrinth.APIKey == "" {
		return nil, fmt.Errorf("modrinth API key not configured. Please set it in config.yaml or use REMORA_MODRINTH_API_KEY environment variable")
	}

	return &ModrinthProvider{
		client: client.NewModrinthClient(cfg.Modrinth.APIKey),
	}, nil
}

// Name returns the provider name
func (p *ModrinthProvider) Name() string {
	return "Modrinth"
}

// Description returns the provider description
func (p *ModrinthProvider) Description() string {
	return "Modrinth modpack platform"
}

// RequiresAPIKey returns whether this provider requires an API key
func (p *ModrinthProvider) RequiresAPIKey() bool {
	return true // Modrinth requires API key for development/staging API
}

// ValidateArgs validates the arguments for Modrinth
func (p *ModrinthProvider) ValidateArgs(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("modrinth re	quires exactly 1 argument: [project-id]")
	}

	if args[0] == "" {
		return fmt.Errorf("project-id cannot be empty")
	}

	return nil
}

// FetchMetadata fetches metadata from Modrinth
func (p *ModrinthProvider) FetchMetadata(args []string) (*models.PlatformMetadata, error) {
	projectID := args[0]

	// Fetch project information
	project, err := p.client.GetProject(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch project information: %w", err)
	}

	// Get the latest version
	versions, err := p.client.GetProjectVersions(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch project versions: %w", err)
	}

	if len(versions) == 0 {
		return nil, fmt.Errorf("no versions found for project %s", projectID)
	}

	// Use the first version (usually the latest)
	latestVersion := versions[0]

	// Determine if this is a server pack based on server_side requirement
	isServerPack := project.ServerSide == "required" || project.ServerSide == "optional"

	// Get download URL from the primary file
	var downloadURL string
	for _, file := range latestVersion.Files {
		if file.Primary {
			downloadURL = file.URL
			break
		}
	}
	if downloadURL == "" && len(latestVersion.Files) > 0 {
		downloadURL = latestVersion.Files[0].URL
	}

	metadata := &models.PlatformMetadata{
		Provider:         "modrinth",
		ModID:            project.ID,
		FileID:           latestVersion.ID,
		Name:             project.Title,
		Version:          latestVersion.VersionNumber,
		IsServerPack:     isServerPack,
		ServerPackFileID: latestVersion.ID, // For Modrinth, same as file ID
		DownloadURL:      downloadURL,
		RawData: map[string]interface{}{
			"project": project,
			"version": latestVersion,
		},
	}

	return metadata, nil
}
