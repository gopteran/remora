package logging

import (
	"os"
	"runtime"
	"testing"

	"github.com/gopteran/remora/pkg/config"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireLogDirWritable skips the test when the fixed system log directory
// used by NewLogger is not writable (e.g. on CI runners without root).
func requireLogDirWritable(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.MkdirAll("/var/log/remora", 0o755); err != nil {
		t.Skipf("cannot create /var/log/remora: %v", err)
	}
	f, err := os.CreateTemp("/var/log/remora", ".probe-*")
	if err != nil {
		t.Skipf("/var/log/remora not writable: %v", err)
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
}

func TestNewLogger_ConsoleOnly(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "", // No file, console only
	}

	logger, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)

	// Test that the level is set correctly
	assert.Equal(t, zerolog.InfoLevel, logger.GetLevel())
}

func TestNewLogger_WithFile(t *testing.T) {
	requireLogDirWritable(t)

	// Create a temporary directory for log files
	logFile := "test.log"

	cfg := config.LogConfig{
		Level: "debug",
		File:  logFile,
	}

	logger, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)
	assert.Equal(t, zerolog.DebugLevel, logger.GetLevel())

	// Test logging to file
	logger.Info().Msg("Test log message")

	// Check if file was created and contains the message
	// Determine expected path based on OS
	var expectedPath string
	if runtime.GOOS == "windows" {
		expectedPath = `C:\ProgramData\remora\logs\test.log`
	} else {
		expectedPath = "/var/log/remora/test.log"
	}

	content, err := os.ReadFile(expectedPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "Test log message")
}

func TestNewLogger_InvalidLogLevel(t *testing.T) {
	cfg := config.LogConfig{
		Level: "invalid",
		File:  "",
	}

	logger, err := NewLogger(cfg)

	require.NoError(t, err)
	assert.NotNil(t, logger)

	// Should default to info level
	assert.Equal(t, zerolog.InfoLevel, logger.GetLevel())
}

func TestNewLogger_PathTraversalPrevention(t *testing.T) {
	requireLogDirWritable(t)
	cfg := config.LogConfig{
		Level: "info",
		File:  "../../../etc/passwd", // Path traversal attempt
	}

	_, err := NewLogger(cfg)

	assert.Error(t, err)
	assert.Equal(t, os.ErrInvalid, err)
}

func TestNewLogger_AbsolutePathPrevention(t *testing.T) {
	requireLogDirWritable(t)
	cfg := config.LogConfig{
		Level: "info",
		File:  "/absolute/path", // Absolute path attempt
	}

	_, err := NewLogger(cfg)

	assert.Error(t, err)
	assert.Equal(t, os.ErrInvalid, err)
}

func TestNewLogger_JSONFormat(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}

	logger, err := NewLogger(cfg)
	require.NoError(t, err)

	// Test JSON output by checking if it contains JSON-like structure
	// This is a basic test - in a real scenario you'd capture output
	logger.Info().Msg("test message")
}

func TestNewLogger_TextFormat(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}

	logger, err := NewLogger(cfg)
	require.NoError(t, err)

	// Test text output
	logger.Info().Msg("test message")
}

func TestNewLogger_AllLevels(t *testing.T) {
	tests := []struct {
		name     string
		level    string
		expected zerolog.Level
	}{
		{"debug", "debug", zerolog.DebugLevel},
		{"info", "info", zerolog.InfoLevel},
		{"warn", "warn", zerolog.WarnLevel},
		{"error", "error", zerolog.ErrorLevel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.LogConfig{
				Level: tt.level,
				File:  "",
			}

			logger, err := NewLogger(cfg)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, logger.GetLevel())
		})
	}
}

func TestLogger_SetLevel(t *testing.T) {
	cfg := config.LogConfig{
		Level: "info",
		File:  "",
	}

	logger, err := NewLogger(cfg)
	require.NoError(t, err)
	assert.Equal(t, zerolog.InfoLevel, logger.GetLevel())

	// Change level
	logger.SetLevel("debug")
	assert.Equal(t, zerolog.DebugLevel, logger.GetLevel())

	logger.SetLevel("error")
	assert.Equal(t, zerolog.ErrorLevel, logger.GetLevel())
}
