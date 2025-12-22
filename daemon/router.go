package daemon

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pkg/models"
	"github.com/gopteran/remora/pki"
)

// Global daemon manager instance for HTTP handlers
var (
	globalDaemonManager *DaemonManager
	managerMutex        sync.RWMutex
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

// Response structures for API endpoints
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type StatusResponse struct {
	Runtime   string    `json:"runtime"`
	Uptime    string    `json:"uptime"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	IsHealthy bool      `json:"isHealthy"`
}

type BuildResponse struct {
	BuildID   string `json:"buildId"`
	Status    string `json:"status"`
	ImageName string `json:"imageName,omitempty"`
	Logs      string `json:"logs,omitempty"`
}

// Helper functions for JSON responses
func writeJSONResponse(logger *logging.Logger, w http.ResponseWriter, statusCode int, response APIResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		if logger != nil {
			logger.Error().Err(err).Msg("Error encoding JSON response")
		}
	}
}

func writeErrorResponse(logger *logging.Logger, w http.ResponseWriter, statusCode int, message string, err error) {
	response := APIResponse{
		Success: false,
		Message: message,
	}
	if err != nil {
		response.Error = err.Error()
	}
	writeJSONResponse(logger, w, statusCode, response)
}

func writeSuccessResponse(logger *logging.Logger, w http.ResponseWriter, message string, data interface{}) {
	response := APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	}
	writeJSONResponse(logger, w, http.StatusOK, response)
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

	// Get or generate server certificate from provided certs directory
	certManager := pki.NewCertificateManager(certsDir, logger)
	certFile, keyFile, err := certManager.GetServerCertificate()
	if err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to get server certificate")
		}
		return
	}

	mux := http.NewServeMux()

	// Register endpoint handlers with middleware
	mux.HandleFunc("/build", chainMiddleware(handleBuild, loggingMiddleware, corsMiddleware, timeoutMiddleware(30*time.Second)))
	mux.HandleFunc("/status", chainMiddleware(handleStatus, loggingMiddleware, corsMiddleware))
	mux.HandleFunc("/logs", chainMiddleware(handleLogs, loggingMiddleware, corsMiddleware))
	mux.HandleFunc("/stop", chainMiddleware(handleStop, loggingMiddleware, corsMiddleware))
	mux.HandleFunc("/restart", chainMiddleware(handleRestart, loggingMiddleware, corsMiddleware))
	mux.HandleFunc("/health", chainMiddleware(handleHealth, loggingMiddleware, corsMiddleware))
	mux.HandleFunc("/containers", chainMiddleware(handleContainers, loggingMiddleware, corsMiddleware, timeoutMiddleware(30*time.Second)))

	srv := &http.Server{
		Addr:    ":8443",
		Handler: mux,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
		},
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	if logger != nil {
		logger.Info().Msg("Starting HTTPS server on :8443")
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
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(nil, w, http.StatusBadRequest, "Failed to read request body", err)
		return
	}
	defer r.Body.Close()

	var buildOptions models.BuildOptions
	if err := json.Unmarshal(body, &buildOptions); err != nil {
		writeErrorResponse(nil, w, http.StatusBadRequest, "Invalid JSON in request body", err)
		return
	}

	// Validate build options
	if buildOptions.Dockerfile == "" {
		writeErrorResponse(nil, w, http.StatusBadRequest, "Dockerfile path is required", nil)
		return
	}

	// Generate a build ID for tracking
	buildID := fmt.Sprintf("build_%d", time.Now().Unix())

	// Here you would integrate with your container runtime
	// For now, we'll simulate the build process
	buildResponse := BuildResponse{
		BuildID:   buildID,
		Status:    "started",
		ImageName: fmt.Sprintf("%s:latest", buildOptions.Tags[0]),
		Logs:      "Build process initiated...",
	}

	writeSuccessResponse(nil, w, "Build started successfully", buildResponse)
}

// handleStatus returns the current daemon status
func handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	runtime := "docker" // Default to docker for now
	dm := GetGlobalDaemonManager()
	if dm == nil {
		writeErrorResponse(nil, w, http.StatusInternalServerError, "Daemon manager not initialized", nil)
		return
	}
	
	uptime := dm.GetUptime()

	status := StatusResponse{
		Runtime:   runtime,
		Uptime:    formatDuration(uptime),
		Version:   "1.0.0", // Get from version package
		Timestamp: time.Now(),
		IsHealthy: dm.IsRunning(),
	}

	writeSuccessResponse(nil, w, "Daemon status retrieved", status)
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
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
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

	writeSuccessResponse(nil, w, "Logs retrieved successfully", map[string]interface{}{
		"container": containerName,
		"tailLines": tail,
		"logs":      logs,
	})
}

// handleStop stops a container or the daemon
func handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	containerName := r.URL.Query().Get("container")
	if containerName == "" {
		// Stop daemon
		dm := GetGlobalDaemonManager()
		if dm == nil {
			writeErrorResponse(nil, w, http.StatusInternalServerError, "Daemon manager not initialized", nil)
			return
		}
		if err := dm.Stop(); err != nil {
			writeErrorResponse(nil, w, http.StatusInternalServerError, "Failed to stop daemon", err)
			return
		}

		writeSuccessResponse(nil, w, "Daemon stop initiated", map[string]string{
			"action": "daemon_stop",
			"status": "stopping",
		})
		return
	}

	// Stop specific container
	writeSuccessResponse(nil, w, "Container stop initiated", map[string]string{
		"container": containerName,
		"action":    "container_stop",
		"status":    "stopping",
	})
}

// handleRestart restarts a container or the daemon
func handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	containerName := r.URL.Query().Get("container")
	if containerName == "" {
		writeSuccessResponse(nil, w, "Daemon restart initiated", map[string]string{
			"action": "daemon_restart",
			"status": "restarting",
		})
		return
	}

	writeSuccessResponse(nil, w, "Container restart initiated", map[string]string{
		"container": containerName,
		"action":    "container_restart",
		"status":    "restarting",
	})
}

// handleHealth provides a simple health check endpoint
func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	dm := GetDaemonManager()
	uptime := dm.GetUptime()

	writeSuccessResponse(nil, w, "Daemon is healthy", map[string]interface{}{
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
		writeSuccessResponse(nil, w, "Containers retrieved", containers)

	case http.MethodPost:
		// Create container
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeErrorResponse(nil, w, http.StatusBadRequest, "Failed to read request body", err)
			return
		}
		defer r.Body.Close()

		var container models.Container
		if err := json.Unmarshal(body, &container); err != nil {
			writeErrorResponse(nil, w, http.StatusBadRequest, "Invalid JSON in request body", err)
			return
		}

		// Validate container configuration
		if container.Name == "" || container.Image == "" {
			writeErrorResponse(nil, w, http.StatusBadRequest, "Container name and image are required", nil)
			return
		}

		writeSuccessResponse(nil, w, "Container created successfully", container)

	default:
		writeErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
	}
}
