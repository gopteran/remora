package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gopteran/remora/pkg/logging"
)

// APIResponse is the standard response structure for all API endpoints
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// StatusResponse contains daemon status information
type StatusResponse struct {
	Runtime   string    `json:"runtime"`
	Uptime    string    `json:"uptime"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	IsHealthy bool      `json:"isHealthy"`
}

// BuildResponse contains build operation response
type BuildResponse struct {
	BuildID   string `json:"buildId"`
	Status    string `json:"status"`
	ImageName string `json:"imageName,omitempty"`
	Logs      string `json:"logs,omitempty"`
}

// WriteJSONResponse writes a JSON response to the client
func WriteJSONResponse(logger *logging.Logger, w http.ResponseWriter, statusCode int, response APIResponse) {
	SetSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Error encoding JSON response")
		}
	}
}

// WriteErrorResponse writes an error response to the client
func WriteErrorResponse(logger *logging.Logger, w http.ResponseWriter, statusCode int, message string, err error) {
	response := APIResponse{
		Success: false,
		Message: message,
	}
	if err != nil {
		response.Error = err.Error()
	}
	WriteJSONResponse(logger, w, statusCode, response)
}

// WriteSuccessResponse writes a success response with data to the client
func WriteSuccessResponse(logger *logging.Logger, w http.ResponseWriter, message string, data interface{}) {
	response := APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	}
	WriteJSONResponse(logger, w, http.StatusOK, response)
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
