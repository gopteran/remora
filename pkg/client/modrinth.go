package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ModrinthClient handles interactions with the Modrinth API
// Currently configured for development/staging API
// For production, change baseURL to "https://api.modrinth.com/v2"
type ModrinthClient struct {
	apiKey  string // Required for staging API
	baseURL string
	client  *http.Client
}

// ModrinthProject represents a project from the Modrinth API
type ModrinthProject struct {
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Categories  []string `json:"categories"`
	ClientSide  string   `json:"client_side"`
	ServerSide  string   `json:"server_side"`
	ProjectType string   `json:"project_type"`
	Downloads   int      `json:"downloads"`
	Followers   int      `json:"followers"`
	CreatedAt   string   `json:"date_created"`
	UpdatedAt   string   `json:"date_modified"`
	Status      string   `json:"status"`
	License     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"license"`
	Versions     []string `json:"versions"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	Gallery      []struct {
		URL         string `json:"url"`
		Featured    bool   `json:"featured"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Created     string `json:"created"`
		Ordering    int    `json:"ordering"`
	} `json:"gallery"`
	FeaturedGallery string `json:"featured_gallery"`
}

// ModrinthVersion represents a version from the Modrinth API
type ModrinthVersion struct {
	ID            string `json:"id"`
	ProjectID     string `json:"project_id"`
	AuthorID      string `json:"author_id"`
	Featured      bool   `json:"featured"`
	Name          string `json:"name"`
	VersionNumber string `json:"version_number"`
	Changelog     string `json:"changelog"`
	DatePublished string `json:"date_published"`
	Downloads     int    `json:"downloads"`
	VersionType   string `json:"version_type"`
	Status        string `json:"status"`
	Files         []struct {
		Hashes struct {
			SHA512 string `json:"sha512"`
			SHA1   string `json:"sha1"`
		} `json:"hashes"`
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Primary  bool   `json:"primary"`
		Size     int64  `json:"size"`
		FileType string `json:"file_type"`
	} `json:"files"`
	Dependencies []struct {
		VersionID      string `json:"version_id"`
		ProjectID      string `json:"project_id"`
		FileName       string `json:"file_name"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
}

// NewModrinthClient creates a new Modrinth API client
// Currently configured for development using staging API
//
// Development: https://staging-api.modrinth.com/v2 (requires API key)
// Production:  https://api.modrinth.com/v2 (API key optional for most operations)
func NewModrinthClient(apiKey string) *ModrinthClient {
	return &ModrinthClient{
		apiKey: apiKey,
		// Use staging API for development - change to "https://api.modrinth.com/v2" for production
		baseURL: "https://staging-api.modrinth.com/v2",
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetProject retrieves project information from Modrinth API
func (c *ModrinthClient) GetProject(projectID string) (*ModrinthProject, error) {
	url := fmt.Sprintf("%s/project/%s", c.baseURL, projectID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Remora/1.0")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var project ModrinthProject
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &project, nil
}

// GetProjectVersions retrieves all versions for a project
func (c *ModrinthClient) GetProjectVersions(projectID string) ([]ModrinthVersion, error) {
	url := fmt.Sprintf("%s/project/%s/version", c.baseURL, projectID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Remora/1.0")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var versions []ModrinthVersion
	if err := json.NewDecoder(resp.Body).Decode(&versions); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return versions, nil
}

// GetVersion retrieves specific version information
func (c *ModrinthClient) GetVersion(versionID string) (*ModrinthVersion, error) {
	url := fmt.Sprintf("%s/version/%s", c.baseURL, versionID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Remora/1.0")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var version ModrinthVersion
	if err := json.NewDecoder(resp.Body).Decode(&version); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &version, nil
}

// DownloadFile downloads a file from the given URL
func (c *ModrinthClient) DownloadFile(url string) ([]byte, error) {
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
