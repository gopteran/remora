package daemon

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gopteran/remora/api"
	"github.com/gopteran/remora/daemon/filesystem"
	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/containers/docker"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pki"
	"github.com/gopteran/remora/server"
)

// Global daemon manager instance for HTTP handlers
var (
	globalDaemonManager        *DaemonManager
	globalCertificateValidator *pki.CertificateValidator
	globalServerManager        *server.Manager
	managerMutex               sync.RWMutex
)

// SetGlobalServerManager sets the server manager used by the HTTP handlers.
func SetGlobalServerManager(m *server.Manager) {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	globalServerManager = m
}

// GetGlobalServerManager returns the server manager used by the HTTP handlers.
func GetGlobalServerManager() *server.Manager {
	managerMutex.RLock()
	defer managerMutex.RUnlock()
	return globalServerManager
}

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

// ListenEnv overrides the address the daemon listens on, e.g. "127.0.0.1:18443".
const ListenEnv = "REMORA_LISTEN"

// DefaultListen is the listen address when ListenEnv is not set.
const DefaultListen = ":8443"

// ListenAddr returns the address the HTTPS server binds to.
func ListenAddr() string {
	if v := os.Getenv(ListenEnv); v != "" {
		return v
	}
	return DefaultListen
}

// StatusHost is ListenAddr as a host:port a local client can dial.
func StatusHost() string {
	addr := ListenAddr()
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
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
	if caData, err := os.ReadFile(clientCAPath); err == nil {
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

	// Server management: manager, Wings-style REST routes and websocket,
	// all behind the same client-certificate check as the routes above.
	serversDir := filesystem.ServersDir
	if serversDir == "" {
		serversDir = filepath.Join(certsDir, "..", "servers")
	}
	serverLog := serverLogger{l: logger}
	manager := server.NewManager(events.GlobalEventBus, serverLog, &docker.EnvironmentFactory{
		DataRoot: serversDir,
		BindIP:   "0.0.0.0",
	})
	SetGlobalServerManager(manager)
	wsHandler := NewWebSocketHandler(manager, events.GlobalEventBus, serverLog)
	defer wsHandler.Close()
	(&ServerAPI{Manager: manager, DataRoot: serversDir, WS: wsHandler}).Register(mux,
		func(h http.HandlerFunc) http.HandlerFunc {
			return chainMiddleware(h, api.CertificationMiddleware(certValidator, logger), loggingMiddleware)
		})

	listenAddr := ListenAddr()
	srv := &http.Server{
		Addr:         listenAddr,
		Handler:      mux,
		TLSConfig:    tlsConfig,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	if logger != nil {
		logger.Info().Msg("Starting HTTPS server with mTLS on " + listenAddr)
		logger.Info().Msg("Client certificates required for all endpoints except /health")
		logger.Info().Msg("Certificate watcher enabled for automatic reloading")
	}

	if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil {
		if logger != nil {
			logger.Fatal().Err(err).Msg("Failed to start HTTPS server")
		}
	}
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

// handleBuild used to pretend to start an image build. Building arbitrary
// host directories from a request is not safe to expose yet, so it says so
// instead of simulating. Servers are created through POST /api/servers.
func handleBuild(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}
	api.WriteErrorResponse(nil, w, http.StatusNotImplemented,
		"Image builds are not available over the API; create servers with POST /api/servers", nil)
}

// handleLogs returns the recent console lines of a server (?container=<uuid>).
func handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}
	mgr := GetGlobalServerManager()
	uuid := r.URL.Query().Get("container")
	if mgr == nil || uuid == "" {
		api.WriteErrorResponse(nil, w, http.StatusBadRequest, "container query parameter is required", nil)
		return
	}
	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			api.WriteErrorResponse(nil, w, http.StatusBadRequest, "tail must be 1-1000", nil)
			return
		}
		tail = n
	}
	s, err := mgr.GetServer(uuid)
	if err != nil {
		api.WriteErrorResponse(nil, w, http.StatusNotFound, "Server not found", err)
		return
	}
	var lines []string
	if rd, err := s.Environment.GetConsole(r.Context()); err == nil && rd != nil {
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
	}
	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	api.WriteSuccessResponse(nil, w, "Logs retrieved successfully", map[string]interface{}{
		"container": uuid,
		"tailLines": tail,
		"logs":      strings.Join(lines, "\n"),
	})
}

// handleStop stops a server (?container=<uuid>) or, without the parameter,
// the daemon.
func handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}

	uuid := r.URL.Query().Get("container")
	if uuid == "" {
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
	powerLegacy(w, uuid, "stop", "Container stop initiated", "stopping")
}

// handleRestart restarts a server (?container=<uuid>).
func handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}
	uuid := r.URL.Query().Get("container")
	if uuid == "" {
		api.WriteErrorResponse(nil, w, http.StatusNotImplemented, "Daemon restart is not supported; restart the service instead", nil)
		return
	}
	powerLegacy(w, uuid, "restart", "Container restart initiated", "restarting")
}

func powerLegacy(w http.ResponseWriter, uuid, action, msg, status string) {
	mgr := GetGlobalServerManager()
	if mgr == nil {
		api.WriteErrorResponse(nil, w, http.StatusInternalServerError, "Server manager not initialized", nil)
		return
	}
	if err := runPower(mgr, mgr.Logger(), uuid, action); err != nil {
		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, server.ErrServerNotFound):
			code = http.StatusNotFound
		case errors.Is(err, server.ErrServerAlreadyRunning), errors.Is(err, server.ErrServerNotRunning):
			code = http.StatusConflict
		}
		api.WriteErrorResponse(nil, w, code, "Container "+action+" failed", err)
		return
	}
	api.WriteSuccessResponse(nil, w, msg, map[string]string{
		"container": uuid,
		"action":    "container_" + action,
		"status":    status,
	})
}

// handleContainers lists the servers this daemon manages. Creating goes
// through POST /api/servers.
func handleContainers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		api.WriteErrorResponse(nil, w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}
	mgr := GetGlobalServerManager()
	if mgr == nil {
		api.WriteErrorResponse(nil, w, http.StatusInternalServerError, "Server manager not initialized", nil)
		return
	}
	all := mgr.AllServers()
	out := make([]serverSummary, 0, len(all))
	for _, sv := range all {
		out = append(out, summarize(sv))
	}
	api.WriteSuccessResponse(nil, w, "Containers retrieved", out)
}
