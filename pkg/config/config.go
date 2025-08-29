package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// Config represents the application configuration
type Config struct {
	// Server configuration
	Server struct {
		Host string `mapstructure:"host"`
		Port int    `mapstructure:"port"`
	} `mapstructure:"server"`

	// Build configuration
	Build struct {
		Dev bool `mapstructure:"dev"`
	} `mapstructure:"build"`

	// Logging configuration
	Logging struct {
		Level  string `mapstructure:"level"`
		Format string `mapstructure:"format"`
		File   string `mapstructure:"file"`
	} `mapstructure:"logging"`

	// Templates configuration
	Templates struct {
		Directory string `mapstructure:"directory"`
	} `mapstructure:"templates"`
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	cfg := &Config{}

	// Set default server configuration
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.Port = 8080

	// Set default logging configuration
	cfg.Logging.Level = "info"
	cfg.Logging.Format = "text"

	// Set default templates configuration
	cfg.Templates.Directory = "templates"

	return cfg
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

func InitiateDefaultConfig() *Config {
	return &Config{
		Server: struct {
			Host string `mapstructure:"host"`
			Port int    `mapstructure:"port"`
		}{
			Host: "0.0.0.0",
			Port: 8080,
		},
		Build: struct {
			Dev bool `mapstructure:"dev"`
		}{
			Dev: false,
		},
		Logging: struct {
			Level  string `mapstructure:"level"`
			Format string `mapstructure:"format"`
			File   string `mapstructure:"file"`
		}{
			Level:  "info",
			Format: "text",
			File:   "remora.log",
		},
	}
}
