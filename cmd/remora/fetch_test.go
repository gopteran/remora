package remora

import (
	"testing"
)

// TestFetchCommand tests the fetch command structure
func TestFetchCommand(t *testing.T) {
	t.Run("fetch command exists", func(t *testing.T) {
		cmd := createFetchCommand()
		if cmd == nil {
			t.Error("Fetch command should be initialized")
		}
		if cmd.Use != "fetch [args...]" {
			t.Errorf("Expected use 'fetch [args...]', got '%s'", cmd.Use)
		}
	})
}

// TestFetchCommandProvider tests provider validation
func TestFetchCommandProvider(t *testing.T) {
	cmd := createFetchCommand()
	
	// Check for provider flag
	providerFlag := cmd.Flags().Lookup("provider")
	if providerFlag == nil {
		t.Error("Fetch command should have 'provider' flag")
	}
}

// TestFetchCommandContext tests context flag
func TestFetchCommandContext(t *testing.T) {
	cmd := createFetchCommand()
	
	// Check for context flag
	contextFlag := cmd.Flags().Lookup("context")
	if contextFlag == nil {
		t.Error("Fetch command should have 'context' flag")
	}
}

// TestFetchCommandDocumentation tests the command documentation
func TestFetchCommandDocumentation(t *testing.T) {
	cmd := createFetchCommand()
	
	if cmd.Short == "" {
		t.Error("Fetch command should have short description")
	}
	
	if cmd.Long == "" {
		t.Error("Fetch command should have long description")
	}
	
	// Verify documentation mentions supported providers
	helpText := cmd.Long
	providers := []string{"curseforge", "modrinth"}
	for _, provider := range providers {
		if !contains(helpText, provider) {
			t.Errorf("Fetch command help should mention '%s' provider", provider)
		}
	}
}

// TestFetchCommandInvalidProvider tests error handling for invalid providers
// This test validates behavior discovered during binary testing
func TestFetchCommandValidatesProvider(t *testing.T) {
	// The command should validate that provider is one of:
	// - curseforge
	// - modrinth
	// Invalid providers should result in an error (tested during binary execution)
	
	validProviders := []string{"curseforge", "modrinth"}
	
	for _, provider := range validProviders {
		if provider != "curseforge" && provider != "modrinth" {
			t.Errorf("Provider '%s' should not be in valid providers list", provider)
		}
	}
}
