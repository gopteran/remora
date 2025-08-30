package filesystem

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gopteran/remora/pkg/logging"
)

// validatePath ensures the path is safe and within expected boundaries
func validatePath(path string) error {
	cleanPath := filepath.Clean(path)
	if strings.Contains(cleanPath, "..") {
		return fmt.Errorf("path traversal detected: %s", path)
	}
	return nil
}

// BackupFile creates a backup of the specified file
func BackupFile(sourcePath string) (string, error) {
	if BackupDir == "" {
		return "", fmt.Errorf("backup directory not initialized, call Init() first")
	}

	// Generate backup filename with timestamp
	timestamp := time.Now().Format("20060102_150405")
	sourceFileName := filepath.Base(sourcePath)
	backupFileName := fmt.Sprintf("%s_%s", timestamp, sourceFileName)
	backupPath := filepath.Join(BackupDir, backupFileName)

	logging.LoggerInstance.Info("Creating backup of: " + sourcePath)
	logging.LoggerInstance.Debug("Backup destination: " + backupPath)

	// Validate paths to prevent path traversal
	if err := validatePath(sourcePath); err != nil {
		logging.LoggerInstance.Error("Invalid source path: " + err.Error())
		return "", err
	}

	// Open source file
	//gosec:disable G304 // Path is validated above
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		logging.LoggerInstance.Error("Failed to open source file: " + err.Error())
		return "", err
	}
	defer srcFile.Close()

	// Create backup file
	//gosec:disable G304 // Path is constructed safely
	backupFile, err := os.Create(backupPath)
	if err != nil {
		logging.LoggerInstance.Error("Failed to create backup file: " + err.Error())
		return "", err
	}
	defer backupFile.Close()

	// Copy contents
	_, err = io.Copy(backupFile, srcFile)
	if err != nil {
		logging.LoggerInstance.Error("Failed to copy file contents: " + err.Error())
		return "", err
	}

	logging.LoggerInstance.Info("Backup created successfully: " + backupPath)
	return backupPath, nil
}

// BackupDirectory creates a backup of an entire directory
func BackupDirectory(sourcePath string) (string, error) {
	if BackupDir == "" {
		return "", fmt.Errorf("backup directory not initialized, call Init() first")
	}

	timestamp := time.Now().Format("20060102_150405")
	sourceName := filepath.Base(sourcePath)
	backupDirName := fmt.Sprintf("%s_%s", timestamp, sourceName)
	backupPath := filepath.Join(BackupDir, backupDirName)

	logging.LoggerInstance.Info("Creating directory backup of: " + sourcePath)
	logging.LoggerInstance.Debug("Backup destination: " + backupPath)

	// Create backup directory
	// Directory permissions are acceptable for this application
	//gosec:disable G301
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		logging.LoggerInstance.Error("Failed to create backup directory: " + err.Error())
		return "", err
	}

	// Walk through source directory and copy files concurrently
	var wg sync.WaitGroup
	var walkErr error
	var mu sync.Mutex

	err := filepath.Walk(sourcePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Calculate relative path
		relPath, err := filepath.Rel(sourcePath, path)
		if err != nil {
			return err
		}

		destPath := filepath.Join(backupPath, relPath)

		if info.IsDir() {
			// Create directory
			return os.MkdirAll(destPath, info.Mode())
		} else {
			wg.Add(1)
			go func(src, dst string) {
				defer wg.Done()
				if err := copyFile(src, dst); err != nil {
					mu.Lock()
					if walkErr == nil {
						walkErr = err
					}
					mu.Unlock()
				}
			}(path, destPath)
		}
		return nil
	})

	wg.Wait()

	if err != nil {
		logging.LoggerInstance.Error("Failed to backup directory: " + err.Error())
		return "", err
	}
	if walkErr != nil {
		logging.LoggerInstance.Error("Failed to backup directory: " + walkErr.Error())
		return "", walkErr
	}

	logging.LoggerInstance.Info("Directory backup created successfully: " + backupPath)
	return backupPath, nil
}

// copyFile copies a single file from src to dst
func copyFile(src, dst string) error {
	// Validate paths to prevent path traversal
	if err := validatePath(src); err != nil {
		return fmt.Errorf("invalid source path: %w", err)
	}
	if err := validatePath(dst); err != nil {
		return fmt.Errorf("invalid destination path: %w", err)
	}

	//gosec:disable G304 // Path is validated above
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	// Get source file info to preserve permissions
	info, err := sourceFile.Stat()
	if err != nil {
		return err
	}

	// Create destination directory if it doesn't exist
	// Directory permissions are acceptable for this application
	//gosec:disable G301
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	//gosec:disable G304 // Path is validated above
	destFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}

// ListBackups returns a list of all backup files/directories
func ListBackups() ([]string, error) {
	if BackupDir == "" {
		return nil, fmt.Errorf("backup directory not initialized, call Init() first")
	}

	logging.LoggerInstance.Debug("Listing backups in: " + BackupDir)

	files, err := filepath.Glob(filepath.Join(BackupDir, "*"))
	if err != nil {
		logging.LoggerInstance.Error("Failed to list backups: " + err.Error())
		return nil, err
	}

	// Convert to relative paths for cleaner output
	var backups []string
	for _, file := range files {
		backups = append(backups, filepath.Base(file))
	}

	logging.LoggerInstance.Debug(fmt.Sprintf("Found %d backups", len(backups)))
	return backups, nil
}

// CleanOldBackups removes backup files older than the specified number of days
func CleanOldBackups(maxAgeDays int) error {
	if BackupDir == "" {
		return fmt.Errorf("backup directory not initialized, call Init() first")
	}

	cutoffTime := time.Now().AddDate(0, 0, -maxAgeDays)
	logging.LoggerInstance.Info(fmt.Sprintf("Cleaning backups older than %d days (before %s)", maxAgeDays, cutoffTime.Format("2006-01-02")))

	files, err := filepath.Glob(filepath.Join(BackupDir, "*"))
	if err != nil {
		logging.LoggerInstance.Error("Failed to list backup files: " + err.Error())
		return err
	}

	removedCount := 0
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			logging.LoggerInstance.Warn("Failed to get file info for: " + file + " - " + err.Error())
			continue
		}

		if info.ModTime().Before(cutoffTime) {
			if err := os.RemoveAll(file); err != nil {
				logging.LoggerInstance.Error("Failed to remove old backup: " + file + " - " + err.Error())
				return err
			}
			logging.LoggerInstance.Debug("Removed old backup: " + file)
			removedCount++
		}
	}

	logging.LoggerInstance.Info(fmt.Sprintf("Cleaned %d old backup(s)", removedCount))
	return nil
}
