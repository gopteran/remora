package pki

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/gopteran/remora/pkg/logging"
)

// ClientCertificateManager manages client certificate registration and storage
type ClientCertificateManager struct {
	certsDir string
	logger   *logging.Logger
}

// NewClientCertificateManager creates a new client certificate manager
func NewClientCertificateManager(certsDir string, logger *logging.Logger) *ClientCertificateManager {
	return &ClientCertificateManager{
		certsDir: certsDir,
		logger:   logger,
	}
}

// GenerateClientCSR generates a Certificate Signing Request for a client
func (ccm *ClientCertificateManager) GenerateClientCSR(commonName string) (csrPEM []byte, keyPEM []byte, err error) {
	// Generate private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create CSR template
	template := x509.CertificateRequest{
		Subject: pkix.Name{
			Organization: []string{"Remora"},
			CommonName:   commonName,
		},
		SignatureAlgorithm: x509.SHA256WithRSA,
	}

	// Create CSR
	csrBytes, err := x509.CreateCertificateRequest(rand.Reader, &template, privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create CSR: %w", err)
	}

	// Encode CSR to PEM
	csrPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrBytes})

	// Encode private key to PEM
	keyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal private key: %w", err)
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes})

	if ccm.logger != nil {
		ccm.logger.Debug().Str("common_name", commonName).Msg("Generated client CSR")
	}

	return csrPEM, keyPEM, nil
}

// SignClientCertificate signs a client certificate from a CSR
func (ccm *ClientCertificateManager) SignClientCertificate(csrPEM []byte, commonName string, validityDays int) (certPEM []byte, err error) {
	// Parse CSR
	csrBlock, _ := pem.Decode(csrPEM)
	if csrBlock == nil {
		return nil, fmt.Errorf("failed to parse CSR PEM")
	}

	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSR: %w", err)
	}

	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("invalid CSR signature: %w", err)
	}

	// Load the server's private key to sign the client cert
	// This would typically come from your PKI system
	// For now, we'll create a self-signed client certificate

	// Create certificate template for client
	template := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			Organization: []string{"Remora"},
			CommonName:   commonName,
		},
		NotBefore: time.Now(),
		NotAfter:  time.Now().AddDate(0, 0, validityDays),
		KeyUsage:  x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageClientAuth,
		},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}

	// For self-signed client certificates, sign with the same private key
	// In production, this should be signed by a proper CA
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	certBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certBytes})

	if ccm.logger != nil {
		ccm.logger.Info().
			Str("common_name", commonName).
			Int("validity_days", validityDays).
			Msg("Signed client certificate")
	}

	return certPEM, nil
}

// RegisterClientCertificate registers a client certificate for mTLS
func (ccm *ClientCertificateManager) RegisterClientCertificate(certPEM []byte, clientName string) error {
	// Ensure clients directory exists
	clientsDir := filepath.Join(ccm.certsDir, "clients")
	if err := os.MkdirAll(clientsDir, 0o750); err != nil {
		return fmt.Errorf("failed to create clients directory: %w", err)
	}

	// Parse certificate to validate
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("failed to parse certificate PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse certificate: %w", err)
	}

	// Save certificate to clients directory
	certPath := filepath.Join(clientsDir, fmt.Sprintf("%s.crt", clientName))
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		return fmt.Errorf("failed to write certificate file: %w", err)
	}

	// Set restrictive permissions
	if err := os.Chmod(certPath, 0o600); err != nil {
		return fmt.Errorf("failed to set certificate file permissions: %w", err)
	}

	if ccm.logger != nil {
		ccm.logger.Info().
			Str("client_name", clientName).
			Str("subject", cert.Subject.String()).
			Str("path", certPath).
			Msg("Registered client certificate")
	}

	return nil
}

// RemoveClientCertificate removes a client certificate from the trusted store
func (ccm *ClientCertificateManager) RemoveClientCertificate(clientName string) error {
	certPath := filepath.Join(ccm.certsDir, "clients", fmt.Sprintf("%s.crt", clientName))

	if err := os.Remove(certPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("certificate not found: %s", clientName)
		}
		return fmt.Errorf("failed to remove certificate: %w", err)
	}

	if ccm.logger != nil {
		ccm.logger.Info().Str("client_name", clientName).Msg("Removed client certificate")
	}

	return nil
}

// ListClientCertificates lists all registered client certificates
func (ccm *ClientCertificateManager) ListClientCertificates() ([]map[string]interface{}, error) {
	clientsDir := filepath.Join(ccm.certsDir, "clients")

	entries, err := os.ReadDir(clientsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []map[string]interface{}{}, nil
		}
		return nil, fmt.Errorf("failed to read clients directory: %w", err)
	}

	var certs []map[string]interface{}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".crt" {
			continue
		}

		certPath := filepath.Join(clientsDir, entry.Name())
		//gosec:disable G304 -- name comes from listing our own clients directory
		certData, err := os.ReadFile(certPath)
		if err != nil {
			if ccm.logger != nil {
				ccm.logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to read certificate file")
			}
			continue
		}

		block, _ := pem.Decode(certData)
		if block == nil {
			continue
		}

		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			if ccm.logger != nil {
				ccm.logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to parse certificate")
			}
			continue
		}

		certInfo := map[string]interface{}{
			"name":       entry.Name()[:len(entry.Name())-4], // Remove .crt extension
			"subject":    cert.Subject.String(),
			"issuer":     cert.Issuer.String(),
			"not_before": cert.NotBefore,
			"not_after":  cert.NotAfter,
			"serial":     cert.SerialNumber.String(),
		}

		certs = append(certs, certInfo)
	}

	return certs, nil
}
