package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	// Test server defaults
	assert.Equal(t, "0.0.0.0", config.Server.Host)
	assert.Equal(t, 8080, config.Server.Port)
	assert.False(t, config.Server.SSL)

	// Test build defaults
	assert.True(t, config.Build.Dev) // From boilerplate config

	// Test logging defaults
	assert.Equal(t, "info", config.Logging.Level)
	assert.Equal(t, "text", config.Logging.Format)
	assert.Equal(t, "remora.log", config.Logging.File)
	assert.Equal(t, "10MB", config.Logging.MaxSize)
	assert.Equal(t, 3, config.Logging.MaxBackups)
	assert.Equal(t, 30, config.Logging.MaxAge)

	// Test templates defaults
	assert.Equal(t, "templates", config.Templates.Directory)

	// Test CurseForge defaults (from boilerplate)
	assert.Equal(t, "1234567890", config.CurseForge.APIKey)
	assert.Empty(t, config.CurseForge.Directory)

	// Test Modrinth defaults (from boilerplate)
	assert.Equal(t, "1234567890", config.Modrinth.APIKey)
	assert.Empty(t, config.Modrinth.Directory)

	// Test platforms defaults
	assert.Nil(t, config.Platforms)
}

func TestLoad_NoConfigFile(t *testing.T) {
	// Test loading when no config file exists
	config, err := Load("/nonexistent/path")

	require.NoError(t, err)
	assert.NotNil(t, config)

	// Should return default config
	defaultConfig := DefaultConfig()
	assert.Equal(t, defaultConfig.Server.Host, config.Server.Host)
	assert.Equal(t, defaultConfig.Server.Port, config.Server.Port)
}

func TestLoad_WithConfigFile(t *testing.T) {
	// Create a temporary config file
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")

	configContent := `
server:
  host: "127.0.0.1"
  port: 9000
  ssl: true
build:
  dev: true
logging:
  level: "debug"
  format: "json"
  file: "test.log"
  max_size: "5MB"
  max_backups: 5
  max_age: 60
curseforge:
  api_key: "test-api-key"
  directory: "/tmp/cf"
modrinth:
  api_key: "test-modrinth-key"
  directory: "/tmp/mr"
`

	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	// Load the config
	config, err := Load(tempDir)

	require.NoError(t, err)
	assert.NotNil(t, config)

	// Verify loaded values
	assert.Equal(t, "127.0.0.1", config.Server.Host)
	assert.Equal(t, 9000, config.Server.Port)
	assert.True(t, config.Server.SSL)
	assert.True(t, config.Build.Dev)
	assert.Equal(t, "debug", config.Logging.Level)
	assert.Equal(t, "json", config.Logging.Format)
	assert.Equal(t, "test.log", config.Logging.File)
	assert.Equal(t, "5MB", config.Logging.MaxSize)
	assert.Equal(t, 5, config.Logging.MaxBackups)
	assert.Equal(t, 60, config.Logging.MaxAge)
	assert.Equal(t, "test-api-key", config.CurseForge.APIKey)
	assert.Equal(t, "/tmp/cf", config.CurseForge.Directory)
	assert.Equal(t, "test-modrinth-key", config.Modrinth.APIKey)
	assert.Equal(t, "/tmp/mr", config.Modrinth.Directory)
}

func TestLoad_WithEnvironmentVariables(t *testing.T) {
	// Test that viper can read environment variables with the REMORA prefix
	testViper := viper.New()
	testViper.AutomaticEnv()
	testViper.SetEnvPrefix("REMORA")

	// Set a test environment variable
	os.Setenv("REMORA_TEST_KEY", "test_value")
	defer os.Unsetenv("REMORA_TEST_KEY")

	// Verify viper can read it
	assert.Equal(t, "test_value", testViper.GetString("test_key"))
}

func TestSave(t *testing.T) {
	// Create a custom config
	config := &Config{
		Server: struct {
			Host string `mapstructure:"host"`
			Port int    `mapstructure:"port"`
			SSL  bool   `mapstructure:"ssl"`
		}{
			Host: "10.0.0.1",
			Port: 3000,
			SSL:  true,
		},
		Build: struct {
			Dev bool `mapstructure:"dev"`
		}{
			Dev: true,
		},
		Logging: struct {
			Level      string `mapstructure:"level"`
			Format     string `mapstructure:"format"`
			File       string `mapstructure:"file"`
			MaxSize    string `mapstructure:"max_size"`
			MaxBackups int    `mapstructure:"max_backups"`
			MaxAge     int    `mapstructure:"max_age"`
		}{
			Level:      "warn",
			Format:     "json",
			File:       "saved.log",
			MaxSize:    "20MB",
			MaxBackups: 10,
			MaxAge:     90,
		},
		Templates: struct {
			Directory string `mapstructure:"directory"`
		}{
			Directory: "custom-templates",
		},
		CurseForge: struct {
			APIKey    string `mapstructure:"api_key"`
			Directory string `mapstructure:"directory"`
		}{
			APIKey:    "saved-api-key",
			Directory: "/saved/cf",
		},
		Modrinth: struct {
			APIKey    string `mapstructure:"api_key"`
			Directory string `mapstructure:"directory"`
		}{
			APIKey:    "saved-modrinth-key",
			Directory: "/saved/mr",
		},
		Platforms: map[string]interface{}{
			"test": "value",
		},
	}

	// Save to temporary file
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "saved-config.yaml")

	err := Save(config, configPath)
	require.NoError(t, err)

	// Verify file exists
	_, err = os.Stat(configPath)
	assert.NoError(t, err)

	// Load the saved config and verify it matches
	loadedConfig, err := Load(tempDir)
	require.NoError(t, err)

	assert.Equal(t, config.Server.Host, loadedConfig.Server.Host)
	assert.Equal(t, config.Server.Port, loadedConfig.Server.Port)
	assert.Equal(t, config.Server.SSL, loadedConfig.Server.SSL)
	assert.Equal(t, config.Build.Dev, loadedConfig.Build.Dev)
	assert.Equal(t, config.Logging.Level, loadedConfig.Logging.Level)
	assert.Equal(t, config.Logging.Format, loadedConfig.Logging.Format)
	assert.Equal(t, config.Logging.File, loadedConfig.Logging.File)
	assert.Equal(t, config.Logging.MaxSize, loadedConfig.Logging.MaxSize)
	assert.Equal(t, config.Logging.MaxBackups, loadedConfig.Logging.MaxBackups)
	assert.Equal(t, config.Logging.MaxAge, loadedConfig.Logging.MaxAge)
	assert.Equal(t, config.Templates.Directory, loadedConfig.Templates.Directory)
	assert.Equal(t, config.CurseForge.APIKey, loadedConfig.CurseForge.APIKey)
	assert.Equal(t, config.CurseForge.Directory, loadedConfig.CurseForge.Directory)
	assert.Equal(t, config.Modrinth.APIKey, loadedConfig.Modrinth.APIKey)
	assert.Equal(t, config.Modrinth.Directory, loadedConfig.Modrinth.Directory)
	assert.Equal(t, config.Platforms, loadedConfig.Platforms)
}

func TestLoad_InvalidConfigFile(t *testing.T) {
	// Create a temporary config file with invalid YAML structure
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")

	// Invalid YAML - unclosed brackets
	invalidConfig := `
server:
  host: "127.0.0.1"
  port: 8080
  ssl: true
  unclosed: [item1, item2
`

	err := os.WriteFile(configPath, []byte(invalidConfig), 0644)
	require.NoError(t, err)

	// Try to load the invalid config
	_, err = Load(tempDir)

	// Should fail during reading or unmarshaling
	assert.Error(t, err)
}
