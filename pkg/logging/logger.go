package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
)

type LogConfig struct {
	Level string `mapstructure:"level"` // "debug", "info", etc.
	File  string `mapstructure:"file"`  // optional log file
}

// Global logger instance
var LoggerInstance *slog.Logger
var logLevel *slog.LevelVar

// NewLogger creates a structured logger based on config
func NewLogger(config LogConfig) (*slog.Logger, *slog.LevelVar, error) {
	var level slog.Level
	switch config.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var writer io.Writer = os.Stdout

	if config.File != "" {
		var logDir string
		if runtime.GOOS == "windows" {
			logDir = `C:\ProgramData\remora\logs`
		} else {
			logDir = "/var/log/remora"
		}
		// Directory permissions are acceptable for this application
		//gosec:disable G301
		if err := os.MkdirAll(logDir, 0o755); err != nil {
			return nil, nil, err
		}

		// Clean the file path to prevent path traversal
		cleanFile := filepath.Clean(config.File)
		if filepath.IsAbs(cleanFile) || filepath.Dir(cleanFile) != "." {
			return nil, nil, os.ErrInvalid
		}

		logPath := filepath.Join(logDir, cleanFile)
		//gosec:disable G304 // Path is validated above
		file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, err
		}
		writer = io.MultiWriter(os.Stdout, file)
	}

	// Create a LevelVar for dynamic level changes
	levelVar := &slog.LevelVar{}
	levelVar.Set(level)

	handler := slog.NewTextHandler(writer, &slog.HandlerOptions{
		AddSource: false,
		Level:     levelVar,
	})

	logger := slog.New(handler)
	return logger, levelVar, nil
}

// InitGlobalLogger initializes the global logger
func InitGlobalLogger(config LogConfig) error {
	logger, levelVar, err := NewLogger(config)
	if err != nil {
		return err
	}
	LoggerInstance = logger
	logLevel = levelVar
	LoggerInstance.Info("Logger initialized")
	return nil
}

// SetGlobalLogLevel dynamically sets the log level
func SetGlobalLogLevel(levelStr string) {
	if LoggerInstance == nil || logLevel == nil {
		return
	}
	var lvl slog.Level
	switch levelStr {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	logLevel.Set(lvl)
	LoggerInstance.Info("Log level set to: " + levelStr)
}
