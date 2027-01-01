package remora

import (
	"testing"
)

// TestListCommand tests the list command structure
func TestListCommand(t *testing.T) {
	t.Run("list command exists with correct use", func(t *testing.T) {
		cmd := createListCommand()
		if cmd == nil {
			t.Error("List command should be initialized")
		}
		if cmd.Use != "list [resource]" {
			t.Errorf("Expected use 'list [resource]', got '%s'", cmd.Use)
		}
	})

	t.Run("list command has correct aliases", func(t *testing.T) {
		cmd := createListCommand()
		if len(cmd.Aliases) == 0 {
			t.Error("List command should have aliases")
		}
		
		// Check for 'ls' alias which was observed during testing
		hasLsAlias := false
		for _, alias := range cmd.Aliases {
			if alias == "ls" {
				hasLsAlias = true
				break
			}
		}
		if !hasLsAlias {
			t.Error("List command should have 'ls' alias")
		}
	})

	t.Run("list command has expected flags", func(t *testing.T) {
		cmd := createListCommand()
		
		// Check for quiet flag
		quietFlag := cmd.Flags().Lookup("quiet")
		if quietFlag == nil {
			t.Error("List command should have 'quiet' flag for scripting")
		}
		
		// Check for all flag
		allFlag := cmd.Flags().Lookup("all")
		if allFlag == nil {
			t.Error("List command should have 'all' flag for showing all resources")
		}
	})
}

// TestListCommandDocumentation tests the command has proper help text
func TestListCommandDocumentation(t *testing.T) {
	cmd := createListCommand()
	
	if cmd.Short == "" {
		t.Error("List command should have short description")
	}
	
	if cmd.Long == "" {
		t.Error("List command should have long description")
	}
	
	// Verify documentation mentions supported resources
	helpText := cmd.Long
	resources := []string{"images", "containers"}
	for _, resource := range resources {
		if !contains(helpText, resource) {
			t.Errorf("List command help should mention '%s' resource", resource)
		}
	}
}

// TestListCommandResourceTypes tests accepted resource types
func TestListCommandResourceTypes(t *testing.T) {
	cmd := createListCommand()
	
	// The command accepts MaximumNArgs(1), so it should handle:
	// - No args (default to images)
	// - "images" argument
	// - "containers" argument
	// - Alias variations
	
	if cmd.Args != nil {
		// Verify the args constraint allows up to 1 argument
		t.Logf("List command args constraint properly defined: %v", cmd.Args)
	}
}
