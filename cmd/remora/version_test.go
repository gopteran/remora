package remora

import (
	"testing"
)

// TestVersionInfoInitialization tests that version info can be set and retrieved
func TestVersionInfoInitialization(t *testing.T) {
	// Set version info
	SetVersionInfo("1.0.0", "abc123", "2025-12-22")

	if versionInfo.Version != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got '%s'", versionInfo.Version)
	}
	if versionInfo.Commit != "abc123" {
		t.Errorf("Expected commit 'abc123', got '%s'", versionInfo.Commit)
	}
	if versionInfo.Date != "2025-12-22" {
		t.Errorf("Expected date '2025-12-22', got '%s'", versionInfo.Date)
	}
}

// TestVersionCommandStructure tests that the version command exists and has correct properties
func TestVersionCommandStructure(t *testing.T) {
	cmd := createVersionCommand()
	
	if cmd == nil {
		t.Error("Version command should be initialized")
	}
	
	if cmd.Use != "version" {
		t.Errorf("Expected command use 'version', got '%s'", cmd.Use)
	}
	
	if cmd.Short == "" {
		t.Error("Version command should have a short description")
	}
	
	if cmd.Long == "" {
		t.Error("Version command should have a long description")
	}
}

// TestVersionInfoDefaults tests that version info has default values
func TestVersionInfoDefaults(t *testing.T) {
	if versionInfo.Version == "" {
		t.Error("Version should have a default value")
	}
}

// TestVersionInfoCanBeModified tests that version info can be modified
func TestVersionInfoCanBeModified(t *testing.T) {
	originalVersion := versionInfo.Version
	
	// Set new version info
	SetVersionInfo("2.0.0", "def456", "2025-12-23")
	
	if versionInfo.Version != "2.0.0" {
		t.Errorf("Version should be updated to '2.0.0', got '%s'", versionInfo.Version)
	}
	
	// Restore original
	SetVersionInfo(originalVersion, "unknown", "unknown")
}
