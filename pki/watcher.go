package pki

import (
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gopteran/remora/pkg/logging"
)

// CertificateWatcher watches certificate directories for changes and reloads them
type CertificateWatcher struct {
	certsDir           string
	certValidator      *CertificateValidator
	tlsConfigMutex     sync.RWMutex
	currentTLSConfig   *tls.Config
	logger             *logging.Logger
	stopChan           chan struct{}
	wg                 sync.WaitGroup
	pollInterval       time.Duration
	lastClientCertHash string
	lastServerCertTime time.Time
}

// NewCertificateWatcher creates a new certificate watcher
func NewCertificateWatcher(certsDir string, certValidator *CertificateValidator, logger *logging.Logger) *CertificateWatcher {
	return &CertificateWatcher{
		certsDir:      certsDir,
		certValidator: certValidator,
		logger:        logger,
		stopChan:      make(chan struct{}),
		pollInterval:  30 * time.Second, // Check every 30 seconds
	}
}

// Start begins watching for certificate changes
func (cw *CertificateWatcher) Start() error {
	if cw.logger != nil {
		cw.logger.Info().
			Str("certs_dir", cw.certsDir).
			Msg("Starting certificate watcher with 30 second poll interval")
	}

	cw.wg.Add(1)
	go cw.watchCertificates()

	return nil
}

// Stop stops the certificate watcher
func (cw *CertificateWatcher) Stop() error {
	if cw.logger != nil {
		cw.logger.Info().Msg("Stopping certificate watcher")
	}

	close(cw.stopChan)
	cw.wg.Wait()

	return nil
}

// SetTLSConfig sets the current TLS configuration (for server cert reloading)
func (cw *CertificateWatcher) SetTLSConfig(tlsConfig *tls.Config) {
	cw.tlsConfigMutex.Lock()
	defer cw.tlsConfigMutex.Unlock()
	cw.currentTLSConfig = tlsConfig
}

// GetTLSConfig gets the current TLS configuration
func (cw *CertificateWatcher) GetTLSConfig() *tls.Config {
	cw.tlsConfigMutex.RLock()
	defer cw.tlsConfigMutex.RUnlock()
	return cw.currentTLSConfig
}

// watchCertificates polls for certificate changes and reloads them
func (cw *CertificateWatcher) watchCertificates() {
	defer cw.wg.Done()

	ticker := time.NewTicker(cw.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-cw.stopChan:
			return
		case <-ticker.C:
			cw.checkAndReloadCertificates()
		}
	}
}

// checkAndReloadCertificates checks if certificates have changed and reloads them
func (cw *CertificateWatcher) checkAndReloadCertificates() {
	// Check client certificates
	if cw.hasClientCertsChanged() {
		if cw.logger != nil {
			cw.logger.Info().Msg("Client certificates changed, reloading...")
		}
		if err := cw.reloadClientCertificates(); err != nil {
			if cw.logger != nil {
				cw.logger.Error().Err(err).Msg("Failed to reload client certificates")
			}
		}
	}

	// Check server certificates
	if cw.hasServerCertChanged() {
		if cw.logger != nil {
			cw.logger.Info().Msg("Server certificate changed, updating TLS configuration...")
		}
		if err := cw.reloadServerCertificate(); err != nil {
			if cw.logger != nil {
				cw.logger.Error().Err(err).Msg("Failed to reload server certificate")
			}
		}
	}
}

// hasClientCertsChanged checks if any client certificates have been added/removed/modified
func (cw *CertificateWatcher) hasClientCertsChanged() bool {
	clientsDir := filepath.Join(cw.certsDir, "clients")

	entries, err := os.ReadDir(clientsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return false
		}
		return false
	}

	var certFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".crt" {
			certFiles = append(certFiles, entry.Name())
		}
	}

	// Simple hash of certificate file list for change detection
	hash := fmt.Sprintf("%v", certFiles)
	if hash != cw.lastClientCertHash {
		cw.lastClientCertHash = hash
		return true
	}

	// Also check modification times
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".crt" {
			info, err := entry.Info()
			if err == nil && info.ModTime().After(time.Now().Add(-cw.pollInterval)) {
				return true
			}
		}
	}

	return false
}

// hasServerCertChanged checks if the server certificate has been renewed
func (cw *CertificateWatcher) hasServerCertChanged() bool {
	serverCertPath := filepath.Join(cw.certsDir, "server.crt")

	stat, err := os.Stat(serverCertPath)
	if err != nil {
		return false
	}

	modTime := stat.ModTime()
	if modTime.After(cw.lastServerCertTime) {
		cw.lastServerCertTime = modTime
		return true
	}

	return false
}

// reloadClientCertificates reloads all client certificates from disk
func (cw *CertificateWatcher) reloadClientCertificates() error {
	if cw.certValidator == nil {
		return fmt.Errorf("certificate validator not set")
	}

	// This triggers the validator to reload certificates from the clients directory
	if err := cw.certValidator.LoadClientCertificates(); err != nil {
		return fmt.Errorf("failed to load client certificates: %w", err)
	}

	if cw.logger != nil {
		cw.logger.Info().Msg("Client certificates reloaded successfully")
	}

	return nil
}

// reloadServerCertificate reloads the server certificate into the TLS configuration
func (cw *CertificateWatcher) reloadServerCertificate() error {
	serverCertPath := filepath.Join(cw.certsDir, "server.crt")
	serverKeyPath := filepath.Join(cw.certsDir, "server.key")

	// Load new server certificate
	cert, err := tls.LoadX509KeyPair(serverCertPath, serverKeyPath)
	if err != nil {
		return fmt.Errorf("failed to load server certificate: %w", err)
	}

	// Update TLS configuration with new certificate
	cw.tlsConfigMutex.Lock()
	if cw.currentTLSConfig != nil {
		cw.currentTLSConfig.Certificates = []tls.Certificate{cert}
	}
	cw.tlsConfigMutex.Unlock()

	if cw.logger != nil {
		cw.logger.Info().Msg("Server certificate reloaded and TLS configuration updated")
	}

	return nil
}

// SetPollInterval sets the interval for checking certificate changes
func (cw *CertificateWatcher) SetPollInterval(interval time.Duration) {
	cw.pollInterval = interval
}
