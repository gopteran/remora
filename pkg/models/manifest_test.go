package models

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMinecraftManifest(t *testing.T) {
	manifest := MinecraftManifest{
		ManifestType:    "minecraftModpack",
		ManifestVersion: 1,
		Name:            "Test Modpack",
		Version:         "1.0.0",
		Author:          "Test Author",
		Description:     "A test modpack",
		Overrides:       "overrides",
	}

	manifest.Minecraft.Version = "1.19.2"
	manifest.Minecraft.ModLoaders = []struct {
		ID      string `json:"id"`
		Primary bool   `json:"primary"`
	}{
		{ID: "forge-43.2.0", Primary: true},
	}

	manifest.Files = []struct {
		ProjectID int  `json:"projectID"`
		FileID    int  `json:"fileID"`
		Required  bool `json:"required"`
	}{
		{ProjectID: 123456, FileID: 789012, Required: true},
		{ProjectID: 234567, FileID: 890123, Required: false},
	}

	// Test basic fields
	if manifest.ManifestType != "minecraftModpack" {
		t.Errorf("expected ManifestType 'minecraftModpack', got %q", manifest.ManifestType)
	}

	if manifest.ManifestVersion != 1 {
		t.Errorf("expected ManifestVersion 1, got %d", manifest.ManifestVersion)
	}

	if manifest.Name != "Test Modpack" {
		t.Errorf("expected Name 'Test Modpack', got %q", manifest.Name)
	}

	if manifest.Version != "1.0.0" {
		t.Errorf("expected Version '1.0.0', got %q", manifest.Version)
	}

	if manifest.Author != "Test Author" {
		t.Errorf("expected Author 'Test Author', got %q", manifest.Author)
	}

	if manifest.Description != "A test modpack" {
		t.Errorf("expected Description 'A test modpack', got %q", manifest.Description)
	}

	if manifest.Overrides != "overrides" {
		t.Errorf("expected Overrides 'overrides', got %q", manifest.Overrides)
	}

	// Test Minecraft section
	if manifest.Minecraft.Version != "1.19.2" {
		t.Errorf("expected Minecraft.Version '1.19.2', got %q", manifest.Minecraft.Version)
	}

	if len(manifest.Minecraft.ModLoaders) != 1 {
		t.Errorf("expected 1 mod loader, got %d", len(manifest.Minecraft.ModLoaders))
	}

	if manifest.Minecraft.ModLoaders[0].ID != "forge-43.2.0" {
		t.Errorf("expected mod loader ID 'forge-43.2.0', got %q", manifest.Minecraft.ModLoaders[0].ID)
	}

	if !manifest.Minecraft.ModLoaders[0].Primary {
		t.Error("expected mod loader to be primary")
	}

	// Test Files section
	if len(manifest.Files) != 2 {
		t.Errorf("expected 2 files, got %d", len(manifest.Files))
	}

	if manifest.Files[0].ProjectID != 123456 {
		t.Errorf("expected first file ProjectID 123456, got %d", manifest.Files[0].ProjectID)
	}

	if manifest.Files[0].FileID != 789012 {
		t.Errorf("expected first file FileID 789012, got %d", manifest.Files[0].FileID)
	}

	if !manifest.Files[0].Required {
		t.Error("expected first file to be required")
	}

	if manifest.Files[1].Required {
		t.Error("expected second file to not be required")
	}
}

func TestContainerMetadata(t *testing.T) {
	metadata := ContainerMetadata{
		Game:           "minecraft",
		ModId:          "test-mod",
		Runtime:        "forge",
		PackageName:    "test-modpack",
		PackageVersion: "1.0.0",
		DownloadUrl:    "https://example.com/download",
		GameVersion:    "1.19.2",
		Author:         "Test Author",
		Description:    "Test description",
	}

	if metadata.Game != "minecraft" {
		t.Errorf("expected Game 'minecraft', got %q", metadata.Game)
	}

	if metadata.ModId != "test-mod" {
		t.Errorf("expected ModId 'test-mod', got %q", metadata.ModId)
	}

	if metadata.Runtime != "forge" {
		t.Errorf("expected Runtime 'forge', got %q", metadata.Runtime)
	}

	if metadata.PackageName != "test-modpack" {
		t.Errorf("expected PackageName 'test-modpack', got %q", metadata.PackageName)
	}

	if metadata.PackageVersion != "1.0.0" {
		t.Errorf("expected PackageVersion '1.0.0', got %q", metadata.PackageVersion)
	}

	if metadata.DownloadUrl != "https://example.com/download" {
		t.Errorf("expected DownloadUrl 'https://example.com/download', got %q", metadata.DownloadUrl)
	}

	if metadata.GameVersion != "1.19.2" {
		t.Errorf("expected GameVersion '1.19.2', got %q", metadata.GameVersion)
	}

	if metadata.Author != "Test Author" {
		t.Errorf("expected Author 'Test Author', got %q", metadata.Author)
	}

	if metadata.Description != "Test description" {
		t.Errorf("expected Description 'Test description', got %q", metadata.Description)
	}
}

func TestLoadManifestSuccess(t *testing.T) {
	// Create a temporary directory with a test manifest
	tempDir := t.TempDir()
	manifestPath := filepath.Join(tempDir, "manifest.json")

	manifestContent := `{
		"manifestType": "minecraftModpack",
		"manifestVersion": 1,
		"name": "Test Modpack",
		"version": "1.0.0",
		"author": "Test Author",
		"description": "A test modpack",
		"minecraft": {
			"version": "1.19.2",
			"modLoaders": [
				{
					"id": "forge-43.2.0",
					"primary": true
				}
			]
		},
		"files": [
			{
				"projectID": 123456,
				"fileID": 789012,
				"required": true
			}
		],
		"overrides": "overrides"
	}`

	err := os.WriteFile(manifestPath, []byte(manifestContent), 0644)
	if err != nil {
		t.Fatalf("failed to create test manifest file: %v", err)
	}

	manifest, err := LoadManifest(tempDir)
	if err != nil {
		t.Errorf("unexpected error loading manifest: %v", err)
	}

	if manifest == nil {
		t.Fatal("expected manifest to be non-nil")
	}

	if manifest.Name != "Test Modpack" {
		t.Errorf("expected Name 'Test Modpack', got %q", manifest.Name)
	}

	if manifest.Minecraft.Version != "1.19.2" {
		t.Errorf("expected Minecraft.Version '1.19.2', got %q", manifest.Minecraft.Version)
	}

	if len(manifest.Files) != 1 {
		t.Errorf("expected 1 file, got %d", len(manifest.Files))
	}
}

func TestLoadManifestFileNotFound(t *testing.T) {
	tempDir := t.TempDir()

	_, err := LoadManifest(tempDir)
	if err == nil {
		t.Error("expected error when manifest file not found, got nil")
	}
}

func TestLoadManifestInvalidJSON(t *testing.T) {
	tempDir := t.TempDir()
	manifestPath := filepath.Join(tempDir, "manifest.json")

	invalidJSON := `{
		"manifestType": "minecraftModpack",
		"manifestVersion": 1,
		"name": "Test Modpack"
		// missing comma and bracket
	`

	err := os.WriteFile(manifestPath, []byte(invalidJSON), 0644)
	if err != nil {
		t.Fatalf("failed to create test manifest file: %v", err)
	}

	_, err = LoadManifest(tempDir)
	if err == nil {
		t.Error("expected error when loading invalid JSON, got nil")
	}
}

func TestToContainerMetadata(t *testing.T) {
	// Create a test manifest
	tempDir := t.TempDir()
	manifestPath := filepath.Join(tempDir, "manifest.json")

	manifestContent := `{
		"manifestType": "minecraftModpack",
		"manifestVersion": 1,
		"name": "Test Modpack",
		"version": "2.1.0",
		"author": "Modpack Creator",
		"description": "An awesome modpack for testing",
		"minecraft": {
			"version": "1.20.1",
			"modLoaders": [
				{
					"id": "forge-47.1.0",
					"primary": true
				}
			]
		}
	}`

	err := os.WriteFile(manifestPath, []byte(manifestContent), 0644)
	if err != nil {
		t.Fatalf("failed to create test manifest file: %v", err)
	}

	manifest, err := LoadManifest(tempDir)
	if err != nil {
		t.Fatalf("failed to load manifest: %v", err)
	}

	metadata := manifest.ToContainerMetadata()
	if metadata == nil {
		t.Fatal("expected metadata to be non-nil")
	}

	if metadata.Game != "minecraft" {
		t.Errorf("expected Game 'minecraft', got %q", metadata.Game)
	}

	if metadata.PackageName != "Test Modpack" {
		t.Errorf("expected PackageName 'Test Modpack', got %q", metadata.PackageName)
	}

	if metadata.PackageVersion != "2.1.0" {
		t.Errorf("expected PackageVersion '2.1.0', got %q", metadata.PackageVersion)
	}

	if metadata.GameVersion != "1.20.1" {
		t.Errorf("expected GameVersion '1.20.1', got %q", metadata.GameVersion)
	}

	if metadata.Author != "Modpack Creator" {
		t.Errorf("expected Author 'Modpack Creator', got %q", metadata.Author)
	}

	if metadata.Description != "An awesome modpack for testing" {
		t.Errorf("expected Description 'An awesome modpack for testing', got %q", metadata.Description)
	}

	if metadata.Runtime != "java-17" {
		t.Errorf("expected Runtime 'java-17', got %q", metadata.Runtime)
	}

	expectedModId := "test_modpack"
	if metadata.ModId != expectedModId {
		t.Errorf("expected ModId '%s', got %q", expectedModId, metadata.ModId)
	}
}
