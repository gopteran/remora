package client

import (
	"context"
	"encoding/json"
	"fmt"

	apperrors "github.com/gopteran/remora/pkg/errors"
	"github.com/gopteran/remora/pkg/utils"
)

// CurseForgeClient handles interactions with the CurseForge API
type CurseForgeClient struct {
	baseURL string
	http    *utils.HTTPClient
}

// CurseForgeFileResponse represents the API response for file information
type CurseForgeFileResponse struct {
	Data CurseForgeFile `json:"data"`
}

// CurseForgeFile represents a file from the CurseForge API
type CurseForgeFile struct {
	ID               int                    `json:"id"`
	GameID           int                    `json:"gameId"`
	ModID            int                    `json:"modId"`
	IsAvailable      bool                   `json:"isAvailable"`
	DisplayName      string                 `json:"displayName"`
	FileName         string                 `json:"fileName"`
	ReleaseType      int                    `json:"releaseType"`
	FileStatus       int                    `json:"fileStatus"`
	Hashes           []CurseForgeHash       `json:"hashes"`
	FileDate         string                 `json:"fileDate"`
	FileLength       int64                  `json:"fileLength"`
	DownloadCount    int                    `json:"downloadCount"`
	FileSizeOnDisk   int64                  `json:"fileSizeOnDisk"`
	DownloadURL      string                 `json:"downloadUrl"`
	GameVersions     []string               `json:"gameVersions"`
	Dependencies     []CurseForgeDependency `json:"dependencies"`
	AlternateFileID  int                    `json:"alternateFileId"`
	IsServerPack     bool                   `json:"isServerPack"`
	ServerPackFileID int                    `json:"serverPackFileId"`
	FileFingerprint  int64                  `json:"fileFingerprint"`
	Modules          []CurseForgeModule     `json:"modules"`
}

// CurseForgeHash represents a file hash
type CurseForgeHash struct {
	Value string `json:"value"`
	Algo  int    `json:"algo"`
}

// CurseForgeDependency represents a mod dependency
type CurseForgeDependency struct {
	ModID        int `json:"modId"`
	RelationType int `json:"relationType"`
}

// CurseForgeModule represents a module in the modpack
type CurseForgeModule struct {
	Name        string `json:"name"`
	Fingerprint int64  `json:"fingerprint"`
}

// NewCurseForgeClient creates a new CurseForge API client
func NewCurseForgeClient(apiKey string) *CurseForgeClient {
	config := utils.DefaultHTTPClientConfig()
	config.APIKey = apiKey
	config.APIKeyHeader = "x-api-key"

	return &CurseForgeClient{
		baseURL: "https://api.curseforge.com/v1",
		http:    utils.NewHTTPClient(config),
	}
}

// GetFile retrieves file information from CurseForge API
func (c *CurseForgeClient) GetFile(ctx context.Context, modID, fileID int) (*CurseForgeFile, error) {
	url := fmt.Sprintf("%s/mods/%d/files/%d", c.baseURL, modID, fileID)

	resp, err := c.http.Get(ctx, url)
	if err != nil {
		return nil, apperrors.Wrap(err, "failed to fetch CurseForge file")
	}

	body, err := c.http.ReadAndClose(resp)
	if err != nil {
		return nil, err
	}

	var response CurseForgeFileResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, apperrors.Wrap(err, "failed to parse CurseForge response")
	}

	return &response.Data, nil
}

// DownloadFile downloads a file from the given URL
func (c *CurseForgeClient) DownloadFile(ctx context.Context, url string) ([]byte, error) {
	resp, err := c.http.Get(ctx, url)
	if err != nil {
		return nil, apperrors.Wrap(err, "failed to download file from CurseForge")
	}

	data, err := c.http.ReadAndClose(resp)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// GetServerPack retrieves server pack information for a given file ID
func (c *CurseForgeClient) GetServerPack(ctx context.Context, modID, serverPackFileID int) (*CurseForgeFile, error) {
	return c.GetFile(ctx, modID, serverPackFileID)
}

// Close closes the HTTP client
func (c *CurseForgeClient) Close() error {
	return c.http.Close()
}
