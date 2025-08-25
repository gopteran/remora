package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	// Test server defaults
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("expected default host '0.0.0.0', got %q", cfg.Server.Host)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("expected default port 8080, got %d", cfg.Server.Port)
	}

	// Test logging defaults
	if cfg.Logging.Level != "info" {
		t.Errorf("expected default log level 'info', got %q", cfg.Logging.Level)
	}

	if cfg.Logging.Format != "text" {
		t.Errorf("expected default log format 'text', got %q", cfg.Logging.Format)
	}

	// Test templates defaults
	if cfg.Templates.Directory != "templates" {
		t.Errorf("expected default templates directory 'templates', got %q", cfg.Templates.Directory)
	}
}

func TestLoadConfigFileNotFound(t *testing.T) {
	// Test loading config when no config file exists
	tempDir := t.TempDir()

	cfg, err := Load(tempDir)
	if err != nil {
		t.Errorf("expected no error when config file not found, got %v", err)
	}

	if cfg == nil {
		t.Fatal("expected config to be non-nil")
	}

	// Should return default config
	expectedCfg := DefaultConfig()
	if cfg.Server.Host != expectedCfg.Server.Host {
		t.Errorf("expected host %q, got %q", expectedCfg.Server.Host, cfg.Server.Host)
	}

	if cfg.Server.Port != expectedCfg.Server.Port {
		t.Errorf("expected port %d, got %d", expectedCfg.Server.Port, cfg.Server.Port)
	}
}

func TestLoadConfigWithValidFile(t *testing.T) {
	// Create a temporary config file
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")

	configContent := `
server:
  host: "localhost"
  port: 9090
build:
  dev: true
logging:
  level: "debug"
  format: "json"
  file: "/var/log/remora.log"
templates:
  directory: "/opt/templates"
`

	err := os.WriteFile(configPath, []byte(configContent), 0644)
	if err != nil {
		t.Fatalf("failed to create test config file: %v", err)
	}

	cfg, err := Load(tempDir)
	if err != nil {
		t.Errorf("unexpected error loading config: %v", err)
	}

	if cfg == nil {
		t.Fatal("expected config to be non-nil")
	}

	// Verify loaded values
	if cfg.Server.Host != "localhost" {
		t.Errorf("expected host 'localhost', got %q", cfg.Server.Host)
	}

	if cfg.Server.Port != 9090 {
		t.Errorf("expected port 9090, got %d", cfg.Server.Port)
	}

	if !cfg.Build.Dev {
		t.Error("expected dev mode to be true")
	}

	if cfg.Logging.Level != "debug" {
		t.Errorf("expected log level 'debug', got %q", cfg.Logging.Level)
	}

	if cfg.Logging.Format != "json" {
		t.Errorf("expected log format 'json', got %q", cfg.Logging.Format)
	}

	if cfg.Logging.File != "/var/log/remora.log" {
		t.Errorf("expected log file '/var/log/remora.log', got %q", cfg.Logging.File)
	}

	if cfg.Templates.Directory != "/opt/templates" {
		t.Errorf("expected templates directory '/opt/templates', got %q", cfg.Templates.Directory)
	}
}

func TestLoadConfigWithInvalidYAML(t *testing.T) {
	// Create a temporary config file with invalid YAML
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")

	invalidYAML := `
server:
  host: "localhost"
  port: not_a_number
  invalid_yaml: [
`

	err := os.WriteFile(configPath, []byte(invalidYAML), 0644)
	if err != nil {
		t.Fatalf("failed to create test config file: %v", err)
	}

	_, err = Load(tempDir)
	if err == nil {
		t.Error("expected error when loading invalid YAML, got nil")
	}
}

func TestLoadConfigWithPartialFile(t *testing.T) {
	// Create a config file with only some values
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")

	partialConfig := `
server:
  port: 3000
logging:
  level: "warn"
`

	err := os.WriteFile(configPath, []byte(partialConfig), 0644)
	if err != nil {
		t.Fatalf("failed to create test config file: %v", err)
	}

	cfg, err := Load(tempDir)
	if err != nil {
		t.Errorf("unexpected error loading config: %v", err)
	}

	if cfg == nil {
		t.Fatal("expected config to be non-nil")
	}

	// Check that specified values are loaded
	if cfg.Server.Port != 3000 {
		t.Errorf("expected port 3000, got %d", cfg.Server.Port)
	}

	if cfg.Logging.Level != "warn" {
		t.Errorf("expected log level 'warn', got %q", cfg.Logging.Level)
	}

	// Check that unspecified values use defaults
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("expected default host '0.0.0.0', got %q", cfg.Server.Host)
	}

	if cfg.Logging.Format != "text" {
		t.Errorf("expected default log format 'text', got %q", cfg.Logging.Format)
	}

	if cfg.Templates.Directory != "templates" {
		t.Errorf("expected default templates directory 'templates', got %q", cfg.Templates.Directory)
	}
}

func TestLoadConfigWithEmptyPath(t *testing.T) {
	// Test loading config with empty path (should search default locations)
	cfg, err := Load("")
	if err != nil {
		t.Errorf("unexpected error when loading config with empty path: %v", err)
	}

	if cfg == nil {
		t.Fatal("expected config to be non-nil")
	}

	// Should return default config since no config file exists in default locations
	expectedCfg := DefaultConfig()
	if cfg.Server.Host != expectedCfg.Server.Host {
		t.Errorf("expected host %q, got %q", expectedCfg.Server.Host, cfg.Server.Host)
	}
}
