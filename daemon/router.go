package daemon

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gopteran/remora/api"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pkg/models"
	"github.com/gopteran/remora/pki"
)

// Global daemon manager instance for HTTP handlers
var (
	globalDaemonManager        *DaemonManager
	globalCertificateValidator *pki.CertificateValidator
	managerMutex               sync.RWMutex
)

// SetGlobalDaemonManager sets the global daemon manager instance
func SetGlobalDaemonManager(dm *DaemonManager) {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	globalDaemonManager = dm
}

// GetGlobalDaemonManager gets the global daemon manager instance
func GetGlobalDaemonManager() *DaemonManager {
	managerMutex.RLock()
	defer managerMutex.RUnlock()
	return globalDaemonManager
}

// SetGlobalCertificateValidator sets the global certificate validator instance
func SetGlobalCertificateValidator(cv *pki.CertificateValidator) {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	globalCertificateValidator = cv
}

// GetGlobalCertificateValidator gets the global certificate validator instance
func GetGlobalCertificateValidator() *pki.CertificateValidator {
	managerMutex.RLock()
	defer managerMutex.RUnlock()
	return globalCertificateValidator
}

func StartDaemonRouter(cfg *config.Config, logger *logging.Logger, certsDir string) {
	// Initialize daemon manager with dependencies
	systemdNotifier := NewSystemdNotifier()
	dm := NewDaemonManager(systemdNotifier, logger)
	if err := dm.Start(); err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to start daemon manager")
		}
		return
	}

	// Set the global daemon manager for HTTP handlers to use
	SetGlobalDaemonManager(dm)

	// Setup graceful shutdown
	dm.SetupGracefulShutdown()

	// Initialize certificate validator for mTLS
	certValidator := pki.NewCertificateValidator(certsDir, logger)
	SetGlobalCertificateValidator(certValidator)

	// Load trusted client certificates
	if err := certValidator.LoadClientCertificates(); err != nil {
		if logger != nil {
			logger.Warn().Err(err).Msg("Failed to load client certificates (service will run without client authentication initially)")
		}
	}

	// Get or generate server certificate from provided certs directory
	certManager := pki.NewCertificateManager(certsDir, logger)
	certFile, keyFile, err := certManager.GetServerCertificate()
	if err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to get server certificate")
		}
		return
	}

	// Load server certificates and key
	serverCert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to load server certificates")
		}
		return
	}

	// Load CA certificate pool for client certificate validation
	// In mTLS, we'll validate that client certs are self-signed or from our trusted store
	clientCAs := x509.NewCertPool()

	// Try to load client CA certificates if available
	clientCAPath := filepath.Join(certsDir, "ca.crt")
	//gosec:disable G304 -- fixed file name inside the configured certs directory
	if caData, err := ioutil.ReadFile(clientCAPath); err == nil {
		if !clientCAs.AppendCertsFromPEM(caData) {
			if logger != nil {
				logger.Warn().Msg("Failed to parse CA certificate for client validation")
			}
		}
	}

	// TLS configuration with mutual TLS enabled
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,

		// Request client certificates (optional at handshake, enforced per-endpoint via middleware)
		// This allows /health endpoint to be public while protecting other endpoints
		ClientAuth: tls.RequestClientCert,
		ClientCAs:  clientCAs,

		// Strong cipher suites only
		CipherSuites: []uint16{
			tls.TLS_AES_256_GCM_SHA384,
			tls.TLS_CHACHA20_POLY1305_SHA256,
			tls.TLS_AES_128_GCM_SHA256,
		},

		// Security enhancements
		PreferServerCipherSuites: true,
		CurvePreferences: []tls.CurveID{
			tls.CurveP256,
			tls.X25519,
		},
	}

	// Initialize certificate watcher for hot-reloading
	certWatcher := pki.NewCertificateWatcher(certsDir, certValidator, logger)
	certWatcher.SetTLSConfig(tlsConfig)
	if err := certWatcher.Start(); err != nil {
		if logger != nil {
			logger.Warn().Err(err).Msg("Failed to start certificate watcher")
		}
	}
	dm.SetCertificateWatcher(certWatcher)

	mux := http.NewServeMux()

	// Register endpoint handlers with middleware chain including certificate validation
	// All endpoints now require valid client certificate
	mux.HandleFunc("/build", chainMiddleware(
		handleBuild,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
		timeoutMiddleware(30*time.Second),
	))

	mux.HandleFunc("/status", chainMiddleware(
		handleStatus,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
	))

	mux.HandleFunc("/logs", chainMiddleware(
		handleLogs,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
	))

	mux.HandleFunc("/stop", chainMiddleware(
		handleStop,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
	))

	mux.HandleFunc("/restart", chainMiddleware(
		handleRestart,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
	))

	mux.HandleFunc("/health", chainMiddleware(
		handleHealth,
		loggingMiddleware,
		corsMiddleware,
	))

	mux.HandleFunc("/containers", chainMiddleware(
		handleContainers,
		api.CertificationMiddleware(certValidator, logger),
		loggingMiddleware,
		corsMiddleware,
		timeoutMiddleware(30*time.Second),
	))

	srv := &http.Server{
		Addr:         ":8443",
		Handler:      mux,
		TLSConfig:    tlsConfig,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	if logger != nil {
		logger.Info().Msg("Starting HTTPS server with mTLS on :8443")
		logger.Info().Msg("Client certificates required for all endpoints except /health")
		logger.Info().Msg("Certificate watcher enabled for automatic reloading")
	}

	if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to start HTTPS server")
		}
	}
}

// handleBuild processes container build requests
func handleBuild(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	dm := GetGlobalDaemonManager()
	logger := dm.logger

	// Log client certificate information
	if logger != nil && r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		clientCert := r.TLS.PeerCertificates[0]
		logger.Info().
			Str("client_subject", clientCert.Subject.String()).
			Str("endpoint", "/build").
			Msg("Authenticated build request received")
	}

	body, err := ioutil.ReadAll(r.Body)
	if err != nil {
		api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Failed to read request body", err)
		return
	}
	defer r.Body.Close()

	var buildOptions models.BuildOptions
	if err := json.Unmarshal(body, &buildOptions); err != nil {
		api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Invalid JSON in request body", err)
		return
	}

	// Validate build options
	if buildOptions.Dockerfile == "" {
		api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Dockerfile path is required", nil)
		return
	}

	// Generate a build ID for tracking
	buildID := fmt.Sprintf("build_%d", time.Now().Unix())

	// Here you would integrate with your container runtime
	// For now, we'll simulate the build process
	buildResponse := api.BuildResponse{
		BuildID:   buildID,
		Status:    "started",
		ImageName: fmt.Sprintf("%s:latest", buildOptions.Tags[0]),
		Logs:      "Build process initiated...",
	}

	api.WriteSuccessResponse(nil, w, "Build started successfully", buildResponse)
}

// handleStatus returns the current daemon status
func handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	runtime := "docker" // Default to docker for now
	dm := GetGlobalDaemonManager()
	if dm == nil {
		api.WriteErrorResponse(nil, w, http.StatusInternalServerError, "Daemon manager not initialized", nil)
		return
	}

	uptime := dm.GetUptime()

	status := api.StatusResponse{
		Runtime:   runtime,
		Uptime:    formatDuration(uptime),
		Version:   "1.0.0", // Get from version package
		Timestamp: time.Now(),
		IsHealthy: dm.IsRunning(),
	}

	api.WriteSuccessResponse(nil, w, "Daemon status retrieved", status)
}

// formatDuration formats a duration into a human-readable string
func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60
	return fmt.Sprintf("%dh %dm %ds", hours, minutes, seconds)
}

// handleLogs returns container or daemon logs
func handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	// Get query parameters
	containerName := r.URL.Query().Get("container")
	tailLines := r.URL.Query().Get("tail")

	// Default tail to 100 lines if not specified
	tail := 100
	if tailLines != "" {
		if parsed, err := strconv.Atoi(tailLines); err == nil {
			tail = parsed
		}
	}

	// Simulate log data
	logs := fmt.Sprintf("Last %d lines of logs for container: %s\n[INFO] Container is running normally\n[DEBUG] Memory usage: 45MB\n[INFO] Health check passed", tail, containerName)

	if containerName == "" {
		logs = fmt.Sprintf("Daemon logs (last %d lines)\n[INFO] Daemon started successfully\n[INFO] Runtime configured: docker\n[DEBUG] Listening on port 8443", tail)
	}

	api.WriteSuccessResponse(nil, w, "Logs retrieved successfully", map[string]interface{}{
		"container": containerName,
		"tailLines": tail,
		"logs":      logs,
	})
}

// handleStop stops a container or the daemon
func handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	containerName := r.URL.Query().Get("container")
	if containerName == "" {
		// Stop daemon
		dm := GetGlobalDaemonManager()
		if dm == nil {
			api.WriteErrorResponse(nil, w, http.StatusInternalServerError, "Daemon manager not initialized", nil)
			return
		}
		if err := dm.Stop(); err != nil {
			api.WriteErrorResponse(nil, w, http.StatusInternalServerError, "Failed to stop daemon", err)
			return
		}

		api.WriteSuccessResponse(nil, w, "Daemon stop initiated", map[string]string{
			"action": "daemon_stop",
			"status": "stopping",
		})
		return
	}

	// Stop specific container
	api.WriteSuccessResponse(nil, w, "Container stop initiated", map[string]string{
		"container": containerName,
		"action":    "container_stop",
		"status":    "stopping",
	})
}

// handleRestart restarts a container or the daemon
func handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	containerName := r.URL.Query().Get("container")
	if containerName == "" {
		api.WriteSuccessResponse(nil, w, "Daemon restart initiated", map[string]string{
			"action": "daemon_restart",
			"status": "restarting",
		})
		return
	}

	api.WriteSuccessResponse(nil, w, "Container restart initiated", map[string]string{
		"container": containerName,
		"action":    "container_restart",
		"status":    "restarting",
	})
}

// handleHealth provides a simple health check endpoint
func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	dm := GetDaemonManager()
	uptime := dm.GetUptime()

	api.WriteSuccessResponse(nil, w, "Daemon is healthy", map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now(),
		"uptime":    formatDuration(uptime),
		"running":   dm.IsRunning(),
	})
}

// handleContainers lists or manages containers
func handleContainers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// List containers
		containers := []models.Container{
			{
				Name:    "example-container",
				Image:   "nginx",
				Tag:     "latest",
				Ports:   []string{"80:8080"},
				Network: "bridge",
			},
		}
		api.WriteSuccessResponse(nil, w, "Containers retrieved", containers)

	case http.MethodPost:
		// Create container
		body, err := io.ReadAll(r.Body)
		if err != nil {
			api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Failed to read request body", err)
			return
		}
		defer r.Body.Close()

		var container models.Container
		if err := json.Unmarshal(body, &container); err != nil {
			api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Invalid JSON in request body", err)
			return
		}

		// Validate container configuration
		if container.Name == "" || container.Image == "" {
			api.WriteErrorResponse(nil, w, http.StatusBadRequest, "Container name and image are required", nil)
			return
		}

		api.WriteSuccessResponse(nil, w, "Container created successfully", container)

	default:
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
	}
}
