package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCurseForgeClient(t *testing.T) {
	apiKey := "test-api-key"
	client := NewCurseForgeClient(apiKey)

	assert.NotNil(t, client)
	assert.Equal(t, "https://api.curseforge.com/v1", client.baseURL)
	assert.NotNil(t, client.http)
}

func TestCurseForgeClient_GetFile_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := CurseForgeFileResponse{
			Data: CurseForgeFile{
				ID:           123,
				ModID:        456,
				DisplayName:  "Test Mod",
				FileName:     "test-mod.jar",
				IsServerPack: true,
				DownloadURL:  "https://example.com/download",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	client := NewCurseForgeClient("test-api-key")
	client.baseURL = server.URL + "/v1"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	file, err := client.GetFile(ctx, 456, 123)

	require.NoError(t, err)
	assert.NotNil(t, file)
	assert.Equal(t, 123, file.ID)
	assert.Equal(t, 456, file.ModID)
	assert.Equal(t, "Test Mod", file.DisplayName)
}

func TestCurseForgeClient_DownloadFile_Success(t *testing.T) {
	expectedData := []byte("mock file content")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(expectedData)
	}))
	defer server.Close()

	client := NewCurseForgeClient("test-api-key")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	data, err := client.DownloadFile(ctx, server.URL+"/download")

	require.NoError(t, err)
	assert.Equal(t, expectedData, data)
}

func TestCurseForgeClient_GetServerPack_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := CurseForgeFileResponse{
			Data: CurseForgeFile{
				ID:           789,
				ModID:        456,
				IsServerPack: true,
				DisplayName:  "Server Pack",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	client := NewCurseForgeClient("test-api-key")
	client.baseURL = server.URL + "/v1"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	file, err := client.GetServerPack(ctx, 456, 789)

	require.NoError(t, err)
	assert.NotNil(t, file)
	assert.Equal(t, 789, file.ID)
	assert.True(t, file.IsServerPack)
}

func TestCurseForgeClient_NetworkError(t *testing.T) {
	client := NewCurseForgeClient("test-api-key")
	client.baseURL = "http://invalid-host-that-does-not-exist-12345.com/v1"

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	file, err := client.GetFile(ctx, 456, 123)

	assert.Error(t, err)
	assert.Nil(t, file)
}
