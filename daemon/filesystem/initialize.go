package filesystem

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/gopteran/remora/pkg/logging"
)

var (
	BackupDir  string
	TempDir    string
	RestoreDir string
	ConfigDir  string
	CertsDir   string
)

func Init() error {
	// Windows support is included for potential future compatibility,
	// even though the primary development and deployment environment is not Windows.
	if runtime.GOOS == "windows" {
		base := `C:\ProgramData\remora`
		BackupDir = filepath.Join(base, "backups")
		TempDir = filepath.Join(base, "tmp")
		RestoreDir = filepath.Join(base, "restores")
		ConfigDir = filepath.Join(base, "config")
		CertsDir = filepath.Join(base, "certs")
	} else {
		base := "/var/lib/remora"
		BackupDir = filepath.Join(base, "backups")
		TempDir = filepath.Join(base, "tmp")
		RestoreDir = filepath.Join(base, "restores")
		ConfigDir = filepath.Join(base, "config")
		CertsDir = filepath.Join(base, "certs")
	}

	logging.LoggerInstance.Info("Filesystem paths initialized")
	logging.LoggerInstance.Debug("BackupDir: " + BackupDir)
	logging.LoggerInstance.Debug("TempDir: " + TempDir)
	logging.LoggerInstance.Debug("RestoreDir: " + RestoreDir)
	logging.LoggerInstance.Debug("ConfigDir: " + ConfigDir)
	logging.LoggerInstance.Debug("CertsDir: " + CertsDir)
	err := createDirs()
	if err != nil {
		logging.LoggerInstance.Error("Failed to create necessary directories: " + err.Error())
		return err
	}

	return nil
}

// createDirs creates the necessary filesystem directories for backups, temp files, and restores.
func createDirs() error {

	for _, dir := range []string{BackupDir, TempDir, RestoreDir, ConfigDir, CertsDir} {
		if dir == "" {
			logging.LoggerInstance.Warn("Skipping creation of empty directory path")
			continue
		}
		// Directory permissions are acceptable for this application
		//gosec:disable G301
		if err := os.MkdirAll(dir, 0755); err != nil {
			logging.LoggerInstance.Error("Failed to create directory: " + dir + " - " + err.Error())
			return err
		}
		logging.LoggerInstance.Debug("Created directory: " + dir)
	}

	logging.LoggerInstance.Info("All filesystem directories created successfully")
	return nil
}


// CleanTempDir removes all files from the temporary directory
func CleanTemp() error {
	if TempDir == "" {
		logging.LoggerInstance.Warn("TempDir not initialized, call Init() first")
		return nil
	}

	logging.LoggerInstance.Info("Cleaning temporary directory: " + TempDir)

	files, err := filepath.Glob(filepath.Join(TempDir, "*"))
	if err != nil {
		logging.LoggerInstance.Error("Failed to list temp files: " + err.Error())
		return err
	}

	for _, file := range files {
		if err := os.RemoveAll(file); err != nil {
			logging.LoggerInstance.Error("Failed to remove temp file: " + file + " - " + err.Error())
			return err
		}
		logging.LoggerInstance.Debug("Removed temp file: " + file)
	}

	logging.LoggerInstance.Info("Temporary directory cleaned successfully")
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
