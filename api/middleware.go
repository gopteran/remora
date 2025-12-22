package api

import (
	"fmt"
	"net/http"

	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pki"
)

// CertificationMiddleware validates client certificates on all requests
func CertificationMiddleware(certValidator *pki.CertificateValidator, logger *logging.Logger) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// Check if TLS connection exists
			if r.TLS == nil {
				WriteErrorResponse(logger, w, http.StatusForbidden, "TLS connection required", fmt.Errorf("no TLS connection"))
				return
			}

			// Check if client certificates are present
			if len(r.TLS.PeerCertificates) == 0 {
				WriteErrorResponse(logger, w, http.StatusForbidden, "Client certificate required", fmt.Errorf("no client certificate presented"))
				return
			}

			// Validate the client certificate
			clientCert := r.TLS.PeerCertificates[0]
			if !certValidator.ValidateClientCertificate(clientCert) {
				if logger != nil {
					logger.Warn().
						Str("subject", clientCert.Subject.String()).
						Str("issuer", clientCert.Issuer.String()).
						Msg("Untrusted client certificate attempted connection")
				}
				WriteErrorResponse(logger, w, http.StatusForbidden, "Client certificate not trusted", fmt.Errorf("certificate not in trusted list"))
				return
			}

			// Add certificate info to request context for downstream handlers
			r.Header.Set("X-Client-Cert-Subject", clientCert.Subject.String())
			r.Header.Set("X-Client-Cert-Fingerprint", pki.GetCertificateFingerprint(clientCert))

			if logger != nil {
				logger.Debug().
					Str("subject", clientCert.Subject.String()).
					Str("method", r.Method).
					Str("path", r.RequestURI).
					Msg("Client certificate validated")
			}

			next(w, r)
		}
	}
}
