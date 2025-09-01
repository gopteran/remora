package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gopteran/remora/boilerplates"
	"github.com/spf13/viper"
)

// Config represents the application configuration
type Config struct {
	// Server configuration
	Server struct {
		Host string `mapstructure:"host"`
		Port int    `mapstructure:"port"`
		SSL  bool   `mapstructure:"ssl"`
	} `mapstructure:"server"`

	// Build configuration
	Build struct {
		Dev bool `mapstructure:"dev"`
	} `mapstructure:"build"`

	// Logging configuration
	Logging struct {
		Level      string `mapstructure:"level"`
		Format     string `mapstructure:"format"`
		File       string `mapstructure:"file"`
		MaxSize    string `mapstructure:"max_size"`
		MaxBackups int    `mapstructure:"max_backups"`
		MaxAge     int    `mapstructure:"max_age"`
	} `mapstructure:"logging"`

	// Templates configuration
	Templates struct {
		Directory string `mapstructure:"directory"`
	} `mapstructure:"templates"`

	// CurseForge API configuration
	CurseForge struct {
		APIKey    string `mapstructure:"api_key"`
		Directory string `mapstructure:"directory"`
	} `mapstructure:"curseforge"`

	// Modrinth API configuration
	Modrinth struct {
		APIKey    string `mapstructure:"api_key"` // Optional for most operations
		Directory string `mapstructure:"directory"`
	} `mapstructure:"modrinth"`

	// Platform configurations for future extensibility
	Platforms map[string]interface{} `mapstructure:"platforms"`
}

// DefaultConfig returns the default configuration by loading from boilerplate
func DefaultConfig() *Config {
	cfg := &Config{}

	// Try to load default config from boilerplate
	defaultConfigData, err := boilerplates.GetFile("config.yaml")
	if err != nil {
		// Fallback to hardcoded defaults if boilerplate is not available
		return fallbackDefaultConfig()
	}

	// Create a temporary viper instance to parse the default config
	tmpViper := viper.New()
	tmpViper.SetConfigType("yaml")

	if err := tmpViper.ReadConfig(bytes.NewReader(defaultConfigData)); err != nil {
		// Fallback to hardcoded defaults if parsing fails
		return fallbackDefaultConfig()
	}

	if err := tmpViper.Unmarshal(cfg); err != nil {
		// Fallback to hardcoded defaults if unmarshaling fails
		return fallbackDefaultConfig()
	}

	// Set any missing template configuration
	if cfg.Templates.Directory == "" {
		cfg.Templates.Directory = "templates"
	}

	return cfg
}

// fallbackDefaultConfig provides hardcoded defaults as a fallback
func fallbackDefaultConfig() *Config {
	return &Config{
		Server: struct {
			Host string `mapstructure:"host"`
			Port int    `mapstructure:"port"`
			SSL  bool   `mapstructure:"ssl"`
		}{
			Host: "0.0.0.0",
			Port: 8080,
			SSL:  false,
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
			Level:      "info",
			Format:     "text",
			File:       "remora.log",
			MaxSize:    "10MB",
			MaxBackups: 3,
			MaxAge:     30,
		},
		Templates: struct {
			Directory string `mapstructure:"directory"`
		}{
			Directory: "templates",
		},
		CurseForge: struct {
			APIKey    string `mapstructure:"api_key"`
			Directory string `mapstructure:"directory"`
		}{
			APIKey:    "",
			Directory: "",
		},
		Modrinth: struct {
			APIKey    string `mapstructure:"api_key"`
			Directory string `mapstructure:"directory"`
		}{
			APIKey:    "",
			Directory: "",
		},
		Platforms: make(map[string]interface{}),
	}
}

// Load loads the configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	config := DefaultConfig()

	viper.SetConfigName("config")
	viper.SetConfigType("yaml")

	// Add configuration paths
	if configPath != "" {
		viper.AddConfigPath(configPath)
	}
	viper.AddConfigPath(".")
	viper.AddConfigPath("./configs")
	viper.AddConfigPath("$HOME/.remora")
	viper.AddConfigPath("/etc/remora")

	// Read environment variables
	viper.AutomaticEnv()
	viper.SetEnvPrefix("REMORA")

	// Read configuration file
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}

	// Unmarshal configuration
	if err := viper.Unmarshal(config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return config, nil
}

// Save saves the configuration to file
func Save(config *Config, path string) error {
	viper.Set("server", config.Server)
	viper.Set("build", config.Build)
	viper.Set("logging", config.Logging)
	viper.Set("templates", config.Templates)
	viper.Set("curseforge", config.CurseForge)
	viper.Set("modrinth", config.Modrinth)
	viper.Set("platforms", config.Platforms)

	// Create directory if it doesn't exist
	dir := filepath.Dir(path)
	// Directory permissions are acceptable for this application
	//gosec:disable G301
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Write configuration file
	if err := viper.WriteConfigAs(path); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// InitiateDefaultConfig creates a new config instance with all default values
// Deprecated: Use DefaultConfig() instead
func InitiateDefaultConfig() *Config {
	return DefaultConfig()
}

// GetLogConfig returns a LogConfig compatible with the logging package
func (c *Config) GetLogConfig() LogConfig {
	return LogConfig{
		Level: c.Logging.Level,
		File:  c.Logging.File,
	}
}

// LogConfig represents logging configuration for the logging package
type LogConfig struct {
	Level string `mapstructure:"level"` // "debug", "info", etc.
	File  string `mapstructure:"file"`  // optional log file
}
