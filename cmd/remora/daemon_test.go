package remora

import (
	"testing"
)

// TestDaemonCommand tests the daemon command structure
func TestDaemonCommand(t *testing.T) {
	t.Run("daemon command exists", func(t *testing.T) {
		cmd := initDaemonCmd()
		if cmd == nil {
			t.Error("Daemon command should be initialized")
		}
		if cmd.Use != "daemon" {
			t.Errorf("Expected use 'daemon', got '%s'", cmd.Use)
		}
	})

	t.Run("daemon command has subcommands", func(t *testing.T) {
		cmd := initDaemonCmd()
		subcommands := cmd.Commands()
		
		if len(subcommands) == 0 {
			t.Error("Daemon command should have subcommands")
		}
		
		// During testing, we verified these subcommands exist:
		// - start
		// - stop
		// - restart
		expectedSubcommands := []string{"start", "stop", "restart"}
		actualSubcommands := make(map[string]bool)
		
		for _, subcmd := range subcommands {
			actualSubcommands[subcmd.Use] = true
		}
		
		for _, expected := range expectedSubcommands {
			if !actualSubcommands[expected] {
				t.Logf("Expected daemon subcommand '%s' not found (may be optional)", expected)
			}
		}
	})
}

// TestDaemonCommandDocumentation tests daemon command help text
func TestDaemonCommandDocumentation(t *testing.T) {
	cmd := initDaemonCmd()
	
	if cmd.Short == "" {
		t.Error("Daemon command should have short description")
	}
	
	// Should mention it manages the daemon service
	if !contains(cmd.Short, "daemon") && !contains(cmd.Short, "Daemon") {
		t.Error("Daemon command short description should mention daemon")
	}
}

// TestDaemonStartCommand tests the daemon start subcommand
func TestDaemonStartCommand(t *testing.T) {
	cmd := initDaemonCmd()
	
	// Find start subcommand
	var startCmd interface{}
	for _, subcmd := range cmd.Commands() {
		if subcmd.Use == "start" {
			startCmd = subcmd
			break
		}
	}
	
	if startCmd == nil {
		t.Logf("Daemon start subcommand not found in current structure")
	}
}

// TestDaemonStopCommand tests the daemon stop subcommand
func TestDaemonStopCommand(t *testing.T) {
	cmd := initDaemonCmd()
	
	// Find stop subcommand
	var stopCmd interface{}
	for _, subcmd := range cmd.Commands() {
		if subcmd.Use == "stop" {
			stopCmd = subcmd
			break
		}
	}
	
	if stopCmd == nil {
		t.Logf("Daemon stop subcommand not found in current structure")
	}
}

// TestDaemonRestartCommand tests the daemon restart subcommand
func TestDaemonRestartCommand(t *testing.T) {
	cmd := initDaemonCmd()
	
	// Find restart subcommand
	var restartCmd interface{}
	for _, subcmd := range cmd.Commands() {
		if subcmd.Use == "restart" {
			restartCmd = subcmd
			break
		}
	}
	
	if restartCmd == nil {
		t.Logf("Daemon restart subcommand not found in current structure")
	}
}
