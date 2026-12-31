package pki

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/gopteran/remora/pkg/logging"
)

// CertificateManager handles certificate generation and management
type CertificateManager struct {
	workDir string
	logger  *logging.Logger
}

// NewCertificateManager creates a new certificate manager
func NewCertificateManager(workDir string, logger *logging.Logger) *CertificateManager {
	return &CertificateManager{
		workDir: workDir,
		logger:  logger,
	}
}

// GenerateSelfSignedCert generates a self-signed certificate if it doesn't exist
func (cm *CertificateManager) GenerateSelfSignedCert(commonName string, validityYears int) (certFile, keyFile string, err error) {
	certFile = filepath.Join(cm.workDir, "server.crt")
	keyFile = filepath.Join(cm.workDir, "server.key")

	// Check if cert and key already exist
	if _, err := os.Stat(certFile); err == nil {
		if _, err := os.Stat(keyFile); err == nil {
			if cm.logger != nil {
				cm.logger.Debug().
					Str("cert_file", certFile).
					Str("key_file", keyFile).
					Msg("Certificate files already exist")
			}
			return certFile, keyFile, nil
		}
	}

	if cm.logger != nil {
		cm.logger.Info().
			Str("common_name", commonName).
			Int("validity_years", validityYears).
			Msg("Generating self-signed certificate")
	}

	// Generate private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create certificate template
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"Remora"},
			CommonName:   commonName,
		},
		NotBefore: time.Now(),
		NotAfter:  time.Now().AddDate(validityYears, 0, 0),
		KeyUsage:  x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
		},
		IPAddresses: []net.IP{
			net.ParseIP("127.0.0.1"),
			net.ParseIP("::1"),
		},
		DNSNames: []string{
			"localhost",
			"127.0.0.1",
			commonName,
		},
	}

	// Create certificate
	certBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to create certificate: %w", err)
	}

	// Ensure directory exists
	if err := os.MkdirAll(cm.workDir, 0o750); err != nil {
		return "", "", fmt.Errorf("failed to create work directory: %w", err)
	}

	// Write certificate file
	//gosec:disable G304 -- path is built by the daemon, not by user input
	certOut, err := os.Create(certFile)
	if err != nil {
		return "", "", fmt.Errorf("failed to create cert file: %w", err)
	}
	defer certOut.Close()

	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: certBytes}); err != nil {
		return "", "", fmt.Errorf("failed to encode certificate: %w", err)
	}

	// Write private key file, created as 0600 so it is never readable by others
	//gosec:disable G304 -- path is built by the daemon, not by user input
	keyOut, err := os.OpenFile(keyFile, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", "", fmt.Errorf("failed to create key file: %w", err)
	}
	defer keyOut.Close()

	keyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to marshal private key: %w", err)
	}

	if err := pem.Encode(keyOut, &pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes}); err != nil {
		return "", "", fmt.Errorf("failed to encode private key: %w", err)
	}

	// Also tighten permissions if the key file already existed
	//
	//gosec:disable G301
	if err := os.Chmod(keyFile, 0o600); err != nil {
		return "", "", fmt.Errorf("failed to set key file permissions: %w", err)
	}

	if cm.logger != nil {
		cm.logger.Info().
			Str("cert_file", certFile).
			Str("key_file", keyFile).
			Msg("Self-signed certificate generated successfully")
	}

	return certFile, keyFile, nil
}

// GetServerCertificate gets or generates a server certificate
func (cm *CertificateManager) GetServerCertificate() (certFile, keyFile string, err error) {
	certFile = filepath.Join(cm.workDir, "server.crt")
	keyFile = filepath.Join(cm.workDir, "server.key")

	// Check if both files exist
	if _, err := os.Stat(certFile); err == nil {
		if _, err := os.Stat(keyFile); err == nil {
			if cm.logger != nil {
				cm.logger.Debug().Msg("Using existing server certificate")
			}
			return certFile, keyFile, nil
		}
	}

	// Generate new certificate
	return cm.GenerateSelfSignedCert("localhost", 1)
}
