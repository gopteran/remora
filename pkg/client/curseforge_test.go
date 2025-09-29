package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCurseForgeClient_GetFile_NetworkError(t *testing.T) {
	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: "http://invalid-host-that-does-not-exist-12345.com/v1",
		client:  &http.Client{Timeout: 1 * time.Second},
	}

	file, err := client.GetFile(456, 123)

	assert.Error(t, err)
	assert.Nil(t, file)
	assert.Contains(t, err.Error(), "failed to make request")
}

func TestNewCurseForgeClient(t *testing.T) {
	apiKey := "test-api-key"
	client := NewCurseForgeClient(apiKey)

	assert.NotNil(t, client)
	assert.Equal(t, apiKey, client.apiKey)
	assert.Equal(t, "https://api.curseforge.com/v1", client.baseURL)
	assert.NotNil(t, client.client)
	assert.Equal(t, 30*time.Second, client.client.Timeout)
}

func TestCurseForgeClient_GetFile_Success(t *testing.T) {
	// Create a mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request
		assert.Equal(t, "GET", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Accept"))
		assert.Equal(t, "Remora/1.0", r.Header.Get("User-Agent"))
		assert.Equal(t, "test-api-key", r.Header.Get("x-api-key"))

		// Return mock response
		response := CurseForgeFileResponse{
			Data: CurseForgeFile{
				ID:          123,
				GameID:      432,
				ModID:       456,
				IsAvailable: true,
				DisplayName: "Test Mod",
				FileName:    "test-mod.jar",
				ReleaseType: 1,
				FileStatus:  4,
				Hashes: []CurseForgeHash{
					{Value: "abc123", Algo: 1},
				},
				FileDate:         "2023-01-01T00:00:00Z",
				FileLength:       1024,
				DownloadCount:    1000,
				FileSizeOnDisk:   2048,
				DownloadURL:      "https://example.com/download",
				GameVersions:     []string{"1.19.2", "1.20.1"},
				IsServerPack:     true,
				ServerPackFileID: 789,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	// Create client with mock server URL
	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: server.URL + "/v1",
		client:  &http.Client{Timeout: 10 * time.Second},
	}

	// Test GetFile
	file, err := client.GetFile(456, 123)

	require.NoError(t, err)
	assert.NotNil(t, file)
	assert.Equal(t, 123, file.ID)
	assert.Equal(t, 456, file.ModID)
	assert.Equal(t, "Test Mod", file.DisplayName)
	assert.Equal(t, "test-mod.jar", file.FileName)
	assert.True(t, file.IsAvailable)
	assert.True(t, file.IsServerPack)
	assert.Equal(t, 789, file.ServerPackFileID)
	assert.Equal(t, "https://example.com/download", file.DownloadURL)
	assert.Equal(t, []string{"1.19.2", "1.20.1"}, file.GameVersions)
}

func TestCurseForgeClient_GetFile_HTTPError(t *testing.T) {
	// Create a mock server that returns an error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("Not Found"))
	}))
	defer server.Close()

	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: server.URL + "/v1",
		client:  &http.Client{Timeout: 10 * time.Second},
	}

	file, err := client.GetFile(456, 123)

	assert.Error(t, err)
	assert.Nil(t, file)
	assert.Contains(t, err.Error(), "API request failed with status 404")
}

func TestCurseForgeClient_GetFile_InvalidJSON(t *testing.T) {
	// Create a mock server that returns invalid JSON
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("invalid json"))
	}))
	defer server.Close()

	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: server.URL + "/v1",
		client:  &http.Client{Timeout: 10 * time.Second},
	}

	file, err := client.GetFile(456, 123)

	assert.Error(t, err)
	assert.Nil(t, file)
	assert.Contains(t, err.Error(), "failed to decode response")
}

func TestCurseForgeClient_DownloadFile_Success(t *testing.T) {
	expectedData := []byte("mock file content")

	// Create a mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET", r.Method)
		assert.Equal(t, "Remora/1.0", r.Header.Get("User-Agent"))

		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(expectedData)
	}))
	defer server.Close()

	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: "https://api.curseforge.com/v1",
		client:  &http.Client{Timeout: 10 * time.Second},
	}

	data, err := client.DownloadFile(server.URL + "/download")

	require.NoError(t, err)
	assert.Equal(t, expectedData, data)
}

func TestCurseForgeClient_DownloadFile_HTTPError(t *testing.T) {
	// Create a mock server that returns an error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: "https://api.curseforge.com/v1",
		client:  &http.Client{Timeout: 10 * time.Second},
	}

	data, err := client.DownloadFile(server.URL + "/download")

	assert.Error(t, err)
	assert.Nil(t, data)
	assert.Contains(t, err.Error(), "download failed with status 403")
}

func TestCurseForgeClient_GetServerPack(t *testing.T) {
	// GetServerPack is just a wrapper around GetFile, so we can test it simply
	client := NewCurseForgeClient("test-key")

	// Mock the GetFile method by creating a test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := CurseForgeFileResponse{
			Data: CurseForgeFile{
				ID:               789,
				ModID:            456,
				IsServerPack:     true,
				DisplayName:      "Server Pack",
				ServerPackFileID: 789,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	// Temporarily replace the client's baseURL for testing
	originalURL := client.baseURL
	client.baseURL = server.URL + "/v1"
	defer func() { client.baseURL = originalURL }()

	file, err := client.GetServerPack(456, 789)

	require.NoError(t, err)
	assert.NotNil(t, file)
	assert.Equal(t, 789, file.ID)
	assert.True(t, file.IsServerPack)
	assert.Equal(t, "Server Pack", file.DisplayName)
}

func TestCurseForgeClient_DownloadFile_NetworkError(t *testing.T) {
	client := &CurseForgeClient{
		apiKey:  "test-api-key",
		baseURL: "https://api.curseforge.com/v1",
		client:  &http.Client{Timeout: 1 * time.Second},
	}

	data, err := client.DownloadFile("http://invalid-host-that-does-not-exist-12345.com/download")

	assert.Error(t, err)
	assert.Nil(t, data)
	assert.Contains(t, err.Error(), "failed to download file")
}
