package filesystem

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/gopteran/remora/pkg/logging"
)

const (
	// DataDirEnv overrides the base directory for all remora state
	// (certs, servers, backups, ...). Default is DefaultBase.
	DataDirEnv = "REMORA_DATA_DIR"
	// DefaultBase is the state directory when DataDirEnv is not set.
	DefaultBase = "/var/lib/remora"
)

var (
	BackupDir  string
	TempDir    string
	RestoreDir string
	ConfigDir  string
	CertsDir   string
	ServersDir string
)

func Init(logger *logging.Logger) error {
	// Windows support is included for potential future compatibility,
	// even though the primary development and deployment environment is not Windows.
	if runtime.GOOS == "windows" {
		base := `C:\ProgramData\remora`
		BackupDir = filepath.Join(base, "backups")
		TempDir = filepath.Join(base, "tmp")
		RestoreDir = filepath.Join(base, "restores")
		ConfigDir = filepath.Join(base, "config")
		CertsDir = filepath.Join(base, "certs")
		ServersDir = filepath.Join(base, "servers")
	} else {
		base := DefaultBase
		if v := os.Getenv(DataDirEnv); v != "" {
			base = v
		}
		BackupDir = filepath.Join(base, "backups")
		TempDir = filepath.Join(base, "tmp")
		RestoreDir = filepath.Join(base, "restores")
		ConfigDir = filepath.Join(base, "config")
		CertsDir = filepath.Join(base, "certs")
		ServersDir = filepath.Join(base, "servers")
	}

	if logger != nil {
		logger.Info().Msg("Filesystem paths initialized")
		logger.Debug().Str("backupDir", BackupDir).Str("tempDir", TempDir).Str("restoreDir", RestoreDir).Str("configDir", ConfigDir).Str("certsDir", CertsDir).Msg("Directories configured")
	}
	err := createDirs(logger)
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to create necessary directories")
		}
		return err
	}

	return nil
}

// createDirs creates the necessary filesystem directories for backups, temp files, and restores.
func createDirs(logger *logging.Logger) error {

	for _, dir := range []string{BackupDir, TempDir, RestoreDir, ConfigDir, CertsDir, ServersDir} {
		if dir == "" {
			if logger != nil {
				logger.Warn().Msg("Skipping creation of empty directory path")
			}
			continue
		}
		// Directory permissions are acceptable for this application
		//gosec:disable G301
		if err := os.MkdirAll(dir, 0755); err != nil {
			if logger != nil {
				logger.Error().Str("directory", dir).Err(err).Msg("Failed to create directory")
			}
			return err
		}
		if logger != nil {
			logger.Debug().Str("directory", dir).Msg("Created directory")
		}
	}

	if logger != nil {
		logger.Info().Msg("All filesystem directories created successfully")
	}
	return nil
}

// CleanTempDir removes all files from the temporary directory
func CleanTemp(logger *logging.Logger) error {
	if TempDir == "" {
		if logger != nil {
			logger.Warn().Msg("TempDir not initialized, call Init() first")
		}
		return nil
	}

	if logger != nil {
		logger.Info().Str("tempDir", TempDir).Msg("Cleaning temporary directory")
	}

	files, err := filepath.Glob(filepath.Join(TempDir, "*"))
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to list temp files")
		}
		return err
	}

	for _, file := range files {
		if err := os.RemoveAll(file); err != nil {
			if logger != nil {
				logger.Error().Str("file", file).Err(err).Msg("Failed to remove temp file")
			}
			return err
		}
		if logger != nil {
			logger.Debug().Str("file", file).Msg("Removed temp file")
		}
	}

	if logger != nil {
		logger.Info().Msg("Temporary directory cleaned successfully")
	}
	return nil
}

// GetDirectoryInfo returns a map containing the absolute paths of the main filesystem directories used by Remora.
// The returned map has the following keys:
//   - "backup":  path to the backup directory
//   - "temp":    path to the temporary files directory
//   - "restore": path to the restore directory
func GetDirectoryInfo() map[string]string {
	return map[string]string{
		"backup":  BackupDir,
		"temp":    TempDir,
		"restore": RestoreDir,
		"config":  ConfigDir,
		"certs":   CertsDir,
	}
}
