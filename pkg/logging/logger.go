package logging

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gopteran/remora/pkg/config"
	"github.com/rs/zerolog"
)

// Logger wraps zerolog.Logger with additional functionality
type Logger struct {
	*zerolog.Logger
}

// NewLogger creates a structured logger based on config
func NewLogger(cfg config.LogConfig) (*Logger, error) {
	var level zerolog.Level
	switch cfg.Level {
	case "debug":
		level = zerolog.DebugLevel
	case "info":
		level = zerolog.InfoLevel
	case "warn":
		level = zerolog.WarnLevel
	case "error":
		level = zerolog.ErrorLevel
	default:
		level = zerolog.InfoLevel
	}

	var writers []io.Writer

	// Always write to console
	consoleWriter := zerolog.ConsoleWriter{
		Out:        os.Stdout,
		TimeFormat: time.RFC3339,
	}
	writers = append(writers, consoleWriter)

	// Add file writer if configured
	if cfg.File != "" {
		var logDir string
		if runtime.GOOS == "windows" {
			logDir = `C:\ProgramData\remora\logs`
		} else {
			logDir = "/var/log/remora"
		}

		// Directory permissions are acceptable for this application
		//
		//gosec:disable G301
		if err := os.MkdirAll(logDir, 0o755); err != nil {
			return nil, err
		}

		// Clean the file path to prevent path traversal
		cleanFile := filepath.Clean(cfg.File)
		if filepath.IsAbs(cleanFile) || filepath.Dir(cleanFile) != "." {
			return nil, os.ErrInvalid
		}

		logPath := filepath.Join(logDir, cleanFile)
		//gosec:disable G304 // Path is validated above
		file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}

		fileWriter := zerolog.ConsoleWriter{
			Out:        file,
			TimeFormat: time.RFC3339,
			NoColor:    true,
		}
		writers = append(writers, fileWriter)
	}

	// Create multi-writer
	var writer io.Writer
	if len(writers) == 1 {
		writer = writers[0]
	} else {
		writer = zerolog.MultiLevelWriter(writers...)
	}

	// Create logger
	zl := zerolog.New(writer).Level(level).With().Timestamp().Caller().Logger()
	logger := &Logger{Logger: &zl}

	return logger, nil
}

// SetLevel dynamically sets the log level
func (l *Logger) SetLevel(levelStr string) {
	var level zerolog.Level
	switch levelStr {
	case "debug":
		level = zerolog.DebugLevel
	case "info":
		level = zerolog.InfoLevel
	case "warn":
		level = zerolog.WarnLevel
	case "error":
		level = zerolog.ErrorLevel
	default:
		level = zerolog.InfoLevel
	}
	// Create a new logger with the updated level
	newLogger := l.Logger.Level(level)
	l.Logger = &newLogger
}
