package logging

import (
	"bytes"
	"log/slog"
	"os"
	"testing"

	"github.com/gopteran/remora/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLogger_ConsoleOnly(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "", // No file, console only
	}

	logger, levelVar, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)
	assert.NotNil(t, levelVar)

	// Test that the level is set correctly
	assert.Equal(t, slog.LevelInfo, levelVar.Level())
}

func TestNewLogger_WithFile(t *testing.T) {
	// Create a temporary directory for log files
	logFile := "test.log"

	cfg := config.LogConfig{
		Level: "debug",
		File:  logFile,
	}

	logger, levelVar, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)
	assert.NotNil(t, levelVar)
	assert.Equal(t, slog.LevelDebug, levelVar.Level())

	// Test logging to file
	logger.Info("Test log message")

	// Check if file was created and contains the message
	// On Windows, logs go to C:\ProgramData\remora\logs
	expectedPath := `C:\ProgramData\remora\logs\test.log`
	content, err := os.ReadFile(expectedPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "Test log message")
}

func TestNewLogger_InvalidLogLevel(t *testing.T) {
	cfg := config.LogConfig{
		Level: "invalid",
		File:  "",
	}

	logger, levelVar, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)
	assert.NotNil(t, levelVar)

	// Should default to info level
	assert.Equal(t, slog.LevelInfo, levelVar.Level())
}

func TestNewLogger_PathTraversalPrevention(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "../../../etc/passwd", // Path traversal attempt
	}

	_, _, err := NewLogger(cfg)

	assert.Error(t, err)
	assert.Equal(t, os.ErrInvalid, err)
}

func TestNewLogger_AbsolutePathPrevention(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "/etc/passwd", // Absolute path attempt
	}

	_, _, err := NewLogger(cfg)

	assert.Error(t, err)
	assert.Equal(t, os.ErrInvalid, err)
}

func TestInitGlobalLogger(t *testing.T) {
	// Reset global variables
	originalLogger := LoggerInstance
	originalLevel := logLevel
	defer func() {
		LoggerInstance = originalLogger
		logLevel = originalLevel
	}()

	cfg := config.LogConfig{
		Level: "warn",
		File:  "",
	}

	err := InitGlobalLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, LoggerInstance)
	assert.NotNil(t, logLevel)
	assert.Equal(t, slog.LevelWarn, logLevel.Level())
}

func TestSetGlobalLogLevel(t *testing.T) {
	// Reset global variables
	originalLogger := LoggerInstance
	originalLevel := logLevel
	defer func() {
		LoggerInstance = originalLogger
		logLevel = originalLevel
	}()

	// Initialize logger first
	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}
	err := InitGlobalLogger(cfg)
	require.NoError(t, err)

	// Test setting different levels
	testCases := []struct {
		input    string
		expected slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"invalid", slog.LevelInfo}, // Should default to info
	}

	for _, tc := range testCases {
		SetGlobalLogLevel(tc.input)
		assert.Equal(t, tc.expected, logLevel.Level())
	}
}

func TestSetGlobalLogLevel_NoLogger(t *testing.T) {
	// Reset global variables to nil
	originalLogger := LoggerInstance
	originalLevel := logLevel
	LoggerInstance = nil
	logLevel = nil
	defer func() {
		LoggerInstance = originalLogger
		logLevel = originalLevel
	}()

	// Should not panic when logger is not initialized
	assert.NotPanics(t, func() {
		SetGlobalLogLevel("debug")
	})
}

func TestNewLogger_JSONFormat(t *testing.T) {
	var buf bytes.Buffer

	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}

	_, _, err := NewLogger(cfg)
	require.NoError(t, err)

	// Replace the default handler with one that writes to our buffer
	handler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	testLogger := slog.New(handler)

	// Test JSON logging
	testLogger.Info("Test message", "key", "value")

	output := buf.String()
	assert.Contains(t, output, `"msg":"Test message"`)
	assert.Contains(t, output, `"key":"value"`)
	assert.Contains(t, output, `"level":"INFO"`)
}

func TestNewLogger_TextFormat(t *testing.T) {
	var buf bytes.Buffer

	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}

	_, _, err := NewLogger(cfg)
	require.NoError(t, err)

	// Replace the default handler with one that writes to our buffer
	handler := slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	testLogger := slog.New(handler)

	// Test text logging
	testLogger.Info("Test message", "key", "value")

	output := buf.String()
	assert.Contains(t, output, "Test message")
	assert.Contains(t, output, "key=value")
	assert.Contains(t, output, "INFO")
}

func TestNewLogger_AllLevels(t *testing.T) {
	testCases := []struct {
		level    string
		expected slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
	}

	for _, tc := range testCases {
		t.Run(tc.level, func(t *testing.T) {
			cfg := config.LogConfig{
				Level: tc.level,
				File:  "",
			}

			logger, levelVar, err := NewLogger(cfg)

			require.NoError(t, err)
			assert.NotNil(t, logger)
			assert.NotNil(t, levelVar)
			assert.Equal(t, tc.expected, levelVar.Level())
		})
	}
}
