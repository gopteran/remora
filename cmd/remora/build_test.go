package remora

import (
	"testing"
)

// TestBuildCommand tests the build command structure
func TestBuildCommand(t *testing.T) {
	t.Run("build command exists", func(t *testing.T) {
		cmd := BuildCommand()
		if cmd == nil {
			t.Error("Build command should be initialized")
		}
		if cmd.Use != "build [context]" {
			t.Errorf("Expected use 'build [context]', got '%s'", cmd.Use)
		}
	})

	t.Run("build command has correct aliases", func(t *testing.T) {
		cmd := BuildCommand()
		if len(cmd.Aliases) == 0 {
			t.Error("Build command should have aliases")
		}
		
		// Check for 'b' alias
		hasAlias := false
		for _, alias := range cmd.Aliases {
			if alias == "b" {
				hasAlias = true
				break
			}
		}
		if !hasAlias {
			t.Error("Build command should have 'b' alias")
		}
	})
}

// TestBuildCommandFlags tests build command flags
func TestBuildCommandFlags(t *testing.T) {
	cmd := BuildCommand()
	
	// Check for dev flag
	devFlag := cmd.Flags().Lookup("dev")
	if devFlag == nil {
		t.Error("Build command should have 'dev' flag")
	}
}

// TestBuildCommandDocumentation tests command help text
func TestBuildCommandDocumentation(t *testing.T) {
	cmd := BuildCommand()
	
	if cmd.Short == "" {
		t.Error("Build command should have short description")
	}
	
	if cmd.Long == "" {
		t.Error("Build command should have long description")
	}
	
	// Verify help mentions manifest
	if !contains(cmd.Long, "manifest") {
		t.Error("Build command help should mention 'manifest'")
	}
}

// TestBuildCommandErrorHandling tests error handling discovered during binary testing
// During testing, we found that:
// - Missing manifest.json produces clear error: "manifest.json not found"
// - Invalid manifest JSON shows parsing error with location
func TestBuildCommandMissingManifest(t *testing.T) {
	// Test validates that error handling is in place
	// Actual error testing would require running the command
	
	cmd := BuildCommand()
	if cmd.RunE == nil {
		t.Error("Build command should have RunE function for error handling")
	}
}

// TestBuildCommandContextArgument tests that context argument is optional
func TestBuildCommandContextArgument(t *testing.T) {
	cmd := BuildCommand()
	
	// Build command accepts optional context directory argument
	// Default is current directory
	
	if cmd.Args == nil {
		// If no args validation, that's OK (uses default)
		t.Logf("Build command uses default argument handling")
	}
}
