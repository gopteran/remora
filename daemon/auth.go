package daemon

import (
	"fmt"
	"net/http"

	"github.com/gopteran/remora/api"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pki"
)

// certValidationMiddleware validates client certificates on all requests
func certValidationMiddleware(certValidator *pki.CertificateValidator, logger *logging.Logger) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// Check if TLS connection exists
			if r.TLS == nil {
				api.WriteErrorResponse(logger, w, http.StatusForbidden, "TLS connection required", fmt.Errorf("no TLS connection"))
				return
			}

			// Check if client certificates are present
			if len(r.TLS.PeerCertificates) == 0 {
				api.WriteErrorResponse(logger, w, http.StatusForbidden, "Client certificate required", fmt.Errorf("no client certificate presented"))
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
				api.WriteErrorResponse(logger, w, http.StatusForbidden, "Client certificate not trusted", fmt.Errorf("certificate not in trusted list"))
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

// SetSecurityHeaders sets recommended security headers on response
func SetSecurityHeaders(w http.ResponseWriter) {
	// Prevent MIME type sniffing
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// Enable XSS protection
	w.Header().Set("X-XSS-Protection", "1; mode=block")

	// Prevent clickjacking
	w.Header().Set("X-Frame-Options", "DENY")

	// Strict Transport Security (HSTS)
	w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")

	// Content Security Policy
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'")

	// Referrer Policy
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

	// Permissions Policy
	w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
}
