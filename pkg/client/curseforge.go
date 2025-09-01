package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// CurseForgeClient handles interactions with the CurseForge API
type CurseForgeClient struct {
	apiKey  string
	baseURL string
	client  *http.Client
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
	return &CurseForgeClient{
		apiKey:  apiKey,
		baseURL: "https://api.curseforge.com/v1",
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetFile retrieves file information from CurseForge API
func (c *CurseForgeClient) GetFile(modID, fileID int) (*CurseForgeFile, error) {
	url := fmt.Sprintf("%s/mods/%d/files/%d", c.baseURL, modID, fileID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add API key header
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Remora/1.0")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var response CurseForgeFileResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &response.Data, nil
}

// DownloadFile downloads a file from the given URL
func (c *CurseForgeClient) DownloadFile(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create download request: %w", err)
	}

	req.Header.Set("User-Agent", "Remora/1.0")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download file: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read download data: %w", err)
	}

	return data, nil
}

// GetServerPack retrieves server pack information for a given file ID
func (c *CurseForgeClient) GetServerPack(modID, serverPackFileID int) (*CurseForgeFile, error) {
	return c.GetFile(modID, serverPackFileID)
}
