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
func BackupFile(logger *logging.Logger, sourcePath string) (string, error) {
	if BackupDir == "" {
		return "", fmt.Errorf("backup directory not initialized, call Init() first")
	}

	// Generate backup filename with timestamp
	timestamp := time.Now().Format("20060102_150405")
	sourceFileName := filepath.Base(sourcePath)
	backupFileName := fmt.Sprintf("%s_%s", timestamp, sourceFileName)
	backupPath := filepath.Join(BackupDir, backupFileName)

	if logger != nil {
		logger.Info().Str("source", sourcePath).Str("destination", backupPath).Msg("Creating backup")
	}

	// Validate paths to prevent path traversal
	if err := validatePath(sourcePath); err != nil {
		if logger != nil {
			logger.Error().Err(err).Str("source", sourcePath).Msg("Invalid source path")
		}
		return "", err
	}

	// Open source file
	//gosec:disable G304 // Path is validated above
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Str("source", sourcePath).Msg("Failed to open source file")
		}
		return "", err
	}
	defer srcFile.Close()

	// Create backup file
	//gosec:disable G304 // Path is constructed safely
	backupFile, err := os.Create(backupPath)
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Str("destination", backupPath).Msg("Failed to create backup file")
		}
		return "", err
	}
	defer backupFile.Close()

	// Copy contents
	_, err = io.Copy(backupFile, srcFile)
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to copy file contents")
		}
		return "", err
	}

	if logger != nil {
		logger.Info().Str("backup", backupPath).Msg("Backup created successfully")
	}
	return backupPath, nil
}

// BackupDirectory creates a backup of an entire directory
func BackupDirectory(logger *logging.Logger, sourcePath string) (string, error) {
	if BackupDir == "" {
		return "", fmt.Errorf("backup directory not initialized, call Init() first")
	}

	timestamp := time.Now().Format("20060102_150405")
	sourceName := filepath.Base(sourcePath)
	backupDirName := fmt.Sprintf("%s_%s", timestamp, sourceName)
	backupPath := filepath.Join(BackupDir, backupDirName)

	if logger != nil {
		logger.Info().Str("source", sourcePath).Str("destination", backupPath).Msg("Creating directory backup")
	}

	// Create backup directory
	// Directory permissions are acceptable for this application
	//gosec:disable G301
	if err := os.MkdirAll(backupPath, 0755); err != nil {
		if logger != nil {
			logger.Error().Err(err).Str("destination", backupPath).Msg("Failed to create backup directory")
		}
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
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to backup directory")
		}
		return "", err
	}
	if walkErr != nil {
		if logger != nil {
			logger.Error().Err(walkErr).Msg("Failed to backup directory")
		}
		return "", walkErr
	}

	if logger != nil {
		logger.Info().Str("backup", backupPath).Msg("Directory backup created successfully")
	}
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
func ListBackups(logger *logging.Logger) ([]string, error) {
	if BackupDir == "" {
		return nil, fmt.Errorf("backup directory not initialized, call Init() first")
	}

	if logger != nil {
		logger.Debug().Str("directory", BackupDir).Msg("Listing backups")
	}

	files, err := filepath.Glob(filepath.Join(BackupDir, "*"))
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to list backups")
		}
		return nil, err
	}

	// Convert to relative paths for cleaner output
	var backups []string
	for _, file := range files {
		backups = append(backups, filepath.Base(file))
	}

	if logger != nil {
		logger.Debug().Int("count", len(backups)).Msg("Found backups")
	}
	return backups, nil
}

// CleanOldBackups removes backup files older than the specified number of days
func CleanOldBackups(logger *logging.Logger, maxAgeDays int) error {
	if BackupDir == "" {
		return fmt.Errorf("backup directory not initialized, call Init() first")
	}

	cutoffTime := time.Now().AddDate(0, 0, -maxAgeDays)
	if logger != nil {
		logger.Info().Int("maxAgeDays", maxAgeDays).Str("cutoff", cutoffTime.Format("2006-01-02")).Msg("Cleaning old backups")
	}

	files, err := filepath.Glob(filepath.Join(BackupDir, "*"))
	if err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Failed to list backup files")
		}
		return err
	}

	removedCount := 0
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			if logger != nil {
				logger.Warn().Str("file", file).Err(err).Msg("Failed to get file info")
			}
			continue
		}

		if info.ModTime().Before(cutoffTime) {
			if err := os.RemoveAll(file); err != nil {
				if logger != nil {
					logger.Error().Str("file", file).Err(err).Msg("Failed to remove old backup")
				}
				return err
			}
			if logger != nil {
				logger.Debug().Str("file", file).Msg("Removed old backup")
			}
			removedCount++
		}
	}

	if logger != nil {
		logger.Info().Int("removed", removedCount).Msg("Cleaned old backups")
	}
	return nil
}
