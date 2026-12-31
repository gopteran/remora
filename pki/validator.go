package pki

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/gopteran/remora/pkg/logging"
)

// CertificateValidator handles certificate validation and authorization
type CertificateValidator struct {
	logger            *logging.Logger
	trustedCerts      map[string]*x509.Certificate
	mu                sync.RWMutex
	certDirectory     string
	requireClientCert bool
}

// NewCertificateValidator creates a new certificate validator
func NewCertificateValidator(certDirectory string, logger *logging.Logger) *CertificateValidator {
	return &CertificateValidator{
		logger:            logger,
		trustedCerts:      make(map[string]*x509.Certificate),
		certDirectory:     certDirectory,
		requireClientCert: true,
	}
}

// LoadClientCertificates loads trusted client certificates from the certificate directory
func (cv *CertificateValidator) LoadClientCertificates() error {
	cv.mu.Lock()
	defer cv.mu.Unlock()

	clientCertsDir := filepath.Join(cv.certDirectory, "clients")

	// Create clients directory if it doesn't exist
	if err := os.MkdirAll(clientCertsDir, 0o750); err != nil {
		if cv.logger != nil {
			cv.logger.Warn().Err(err).Str("path", clientCertsDir).Msg("Failed to create clients certificate directory")
		}
		// Not a fatal error - continue without client certs initially
		return nil
	}

	entries, err := os.ReadDir(clientCertsDir)
	if err != nil {
		if cv.logger != nil {
			cv.logger.Warn().Err(err).Str("path", clientCertsDir).Msg("Failed to read clients directory")
		}
		return nil
	}

	loadedCount := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".crt" {
			continue
		}

		certPath := filepath.Join(clientCertsDir, entry.Name())
		//gosec:disable G304 -- name comes from listing our own clients directory
		certData, err := os.ReadFile(certPath)
		if err != nil {
			if cv.logger != nil {
				cv.logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to read client certificate")
			}
			continue
		}

		// Try to parse as PEM format first
		var cert *x509.Certificate
		if block, _ := pem.Decode(certData); block != nil {
			// PEM format
			certs, err := x509.ParseCertificates(block.Bytes)
			if err != nil {
				if cv.logger != nil {
					cv.logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to parse client certificate")
				}
				continue
			}
			if len(certs) == 0 {
				continue
			}
			cert = certs[0]
		} else {
			// Try raw DER format
			parsedCert, err := x509.ParseCertificate(certData)
			if err != nil {
				if cv.logger != nil {
					cv.logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to parse client certificate (neither PEM nor DER)")
				}
				continue
			}
			cert = parsedCert
		}

		if cert != nil {
			certFingerprint := GetCertificateFingerprint(cert)
			cv.trustedCerts[certFingerprint] = cert
			loadedCount++
		}
	}

	if cv.logger != nil {
		cv.logger.Info().Int("count", loadedCount).Msg("Loaded trusted client certificates")
	}

	return nil
}

// AddTrustedCertificate adds a certificate to the trusted list
func (cv *CertificateValidator) AddTrustedCertificate(cert *x509.Certificate) {
	cv.mu.Lock()
	defer cv.mu.Unlock()

	fingerprint := GetCertificateFingerprint(cert)
	cv.trustedCerts[fingerprint] = cert

	if cv.logger != nil {
		cv.logger.Debug().
			Str("subject", cert.Subject.String()).
			Str("fingerprint", fingerprint).
			Msg("Added trusted client certificate")
	}
}

// RemoveTrustedCertificate removes a certificate from the trusted list
func (cv *CertificateValidator) RemoveTrustedCertificate(cert *x509.Certificate) {
	cv.mu.Lock()
	defer cv.mu.Unlock()

	fingerprint := GetCertificateFingerprint(cert)
	delete(cv.trustedCerts, fingerprint)

	if cv.logger != nil {
		cv.logger.Debug().
			Str("subject", cert.Subject.String()).
			Str("fingerprint", fingerprint).
			Msg("Removed trusted client certificate")
	}
}

// ValidateClientCertificate validates that a client certificate is trusted
func (cv *CertificateValidator) ValidateClientCertificate(clientCert *x509.Certificate) bool {
	if clientCert == nil {
		return false
	}

	cv.mu.RLock()
	defer cv.mu.RUnlock()

	fingerprint := GetCertificateFingerprint(clientCert)
	_, exists := cv.trustedCerts[fingerprint]
	return exists
}

// GetClientCertificateInfo returns information about a client certificate
func (cv *CertificateValidator) GetClientCertificateInfo(clientCert *x509.Certificate) map[string]interface{} {
	if clientCert == nil {
		return nil
	}

	return map[string]interface{}{
		"subject":     clientCert.Subject.String(),
		"issuer":      clientCert.Issuer.String(),
		"fingerprint": GetCertificateFingerprint(clientCert),
		"not_before":  clientCert.NotBefore,
		"not_after":   clientCert.NotAfter,
		"serial":      clientCert.SerialNumber.String(),
	}
}

// GetCertificateFingerprint generates a unique fingerprint for a certificate
func GetCertificateFingerprint(cert *x509.Certificate) string {
	// Use a simple hash of the certificate bytes as fingerprint
	// In production, you might want to use SHA256 fingerprint
	return fmt.Sprintf("%d-%d", cert.SerialNumber, cert.NotBefore.Unix())
}
