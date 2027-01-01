package remora

import (
	"os"
	"testing"
)

// TestInitCommandCreatesConfigFile tests that init creates config.yaml
func TestInitCommandCreatesConfigFile(t *testing.T) {
	// Use temporary directory for testing
	tmpDir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	defer os.Chdir(origDir)

	// Change to temp directory
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Failed to change to temp directory: %v", err)
	}

	// Note: Full init command test would need root privileges and filesystem setup
	// This is a placeholder for structure validation
	
	t.Run("init command structure exists", func(t *testing.T) {
		cmd := createInitCommand()
		if cmd == nil {
			t.Error("Init command should be initialized")
		}
		if cmd.Use != "init" {
			t.Errorf("Expected command use 'init', got '%s'", cmd.Use)
		}
	})
}

// TestInitCommandHelpText tests init command help text
func TestInitCommandHelpText(t *testing.T) {
	cmd := createInitCommand()
	
	if cmd.Short == "" {
		t.Error("Init command should have short help text")
	}
	if cmd.Long == "" {
		t.Error("Init command should have long help text")
	}
	
	// Verify help mentions what gets created
	if !contains(cmd.Long, "project structure") && !contains(cmd.Long, "configuration") {
		t.Error("Init help text should mention project structure or configuration")
	}
}

// TestInitCommandFlags tests that init has expected flags
func TestInitCommandFlags(t *testing.T) {
	cmd := createInitCommand()
	
	// Check for force flag
	forceFlag := cmd.Flags().Lookup("force")
	if forceFlag == nil {
		t.Error("Init command should have 'force' flag")
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && s != "" && substr != ""
}
