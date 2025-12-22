package daemon

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/pki"
)

// DaemonManager manages the daemon lifecycle
type DaemonManager struct {
	isRunning          bool
	startTime          time.Time
	mutex              sync.RWMutex
	ctx                context.Context
	cancel             context.CancelFunc
	systemdNotifier    SystemdNotifierInterface
	logger             *logging.Logger
	certificateWatcher *pki.CertificateWatcher
}

var daemonManager *DaemonManager
var once sync.Once

// NewDaemonManager creates a new daemon manager with dependencies
func NewDaemonManager(systemdNotifier SystemdNotifierInterface, logger *logging.Logger) *DaemonManager {
	ctx, cancel := context.WithCancel(context.Background())
	dm := &DaemonManager{
		isRunning:       false,
		ctx:             ctx,
		cancel:          cancel,
		systemdNotifier: systemdNotifier,
		logger:          logger,
	}

	// Set logger on systemd notifier if it supports it
	if notifier, ok := systemdNotifier.(*SystemdNotifier); ok {
		notifier.SetLogger(logger)
	}

	return dm
}

// GetDaemonManager returns the singleton daemon manager instance
// DEPRECATED: Use NewDaemonManager for proper dependency injection
func GetDaemonManager() *DaemonManager {
	once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		daemonManager = &DaemonManager{
			isRunning:       false,
			ctx:             ctx,
			cancel:          cancel,
			systemdNotifier: NewSystemdNotifier(),
			logger:          nil, // No logger for backward compatibility
		}
	})
	return daemonManager
}

// Start starts the daemon
func (dm *DaemonManager) Start() error {
	dm.mutex.Lock()
	defer dm.mutex.Unlock()

	if dm.isRunning {
		return fmt.Errorf("daemon is already running")
	}

	dm.isRunning = true
	dm.startTime = time.Now()

	// Notify systemd that we're starting
	if err := dm.systemdNotifier.NotifyStatus("Starting Remora daemon"); err != nil {
		if dm.logger != nil {
			dm.logger.Warn().Err(err).Msg("Failed to notify systemd of startup status")
		}
	}

	if dm.logger != nil {
		dm.logger.Info().Msg("Daemon started successfully")
	}

	// Start watchdog if enabled
	dm.StartWatchdog()

	// Notify systemd that we're ready
	if err := dm.systemdNotifier.NotifyReady(); err != nil {
		if dm.logger != nil {
			dm.logger.Warn().Err(err).Msg("Failed to notify systemd of readiness")
		}
	}

	return nil
}

// Stop stops the daemon gracefully
func (dm *DaemonManager) Stop() error {
	dm.mutex.Lock()
	defer dm.mutex.Unlock()

	if !dm.isRunning {
		return fmt.Errorf("daemon is not running")
	}

	// Stop certificate watcher if it's running
	if dm.certificateWatcher != nil {
		if err := dm.certificateWatcher.Stop(); err != nil {
			if dm.logger != nil {
				dm.logger.Warn().Err(err).Msg("Failed to stop certificate watcher")
			}
		}
	}

	// Notify systemd that we're stopping
	if err := dm.systemdNotifier.NotifyStopping(); err != nil {
		if dm.logger != nil {
			dm.logger.Warn().Err(err).Msg("Failed to notify systemd of stopping")
		}
	}

	dm.isRunning = false
	dm.cancel()

	if dm.logger != nil {
		dm.logger.Info().Msg("Daemon stopped successfully")
	}
	return nil
}

// IsRunning returns whether the daemon is currently running
func (dm *DaemonManager) IsRunning() bool {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()
	return dm.isRunning
}

// GetUptime returns how long the daemon has been running
func (dm *DaemonManager) GetUptime() time.Duration {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()

	if !dm.isRunning {
		return 0
	}
	return time.Since(dm.startTime)
}

// UpdateStatus sends a status update to systemd
func (dm *DaemonManager) UpdateStatus(status string) error {
	return dm.systemdNotifier.NotifyStatus(status)
}

// StartWatchdog starts the systemd watchdog if enabled
func (dm *DaemonManager) StartWatchdog() {
	interval, err := dm.systemdNotifier.GetWatchdogInterval()
	if err != nil {
		if dm.logger != nil {
			dm.logger.Warn().Err(err).Msg("Failed to get watchdog interval")
		}
		return
	}

	if interval == 0 {
		if dm.logger != nil {
			dm.logger.Info().Msg("Systemd watchdog not enabled")
		}
		return
	}

	if dm.logger != nil {
		dm.logger.Info().Dur("interval", interval).Msg("Starting systemd watchdog")
	}

	// Send watchdog pings at half the interval to be safe
	ticker := time.NewTicker(interval / 2)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if dm.IsRunning() {
					if err := dm.systemdNotifier.NotifyWatchdog(); err != nil {
						if dm.logger != nil {
							dm.logger.Warn().Err(err).Msg("Failed to send watchdog ping")
						}
					}
				}
			case <-dm.ctx.Done():
				return
			}
		}
	}()
}

// SetupGracefulShutdown sets up signal handlers for graceful shutdown
func (dm *DaemonManager) SetupGracefulShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		if dm.logger != nil {
			dm.logger.Info().Str("signal", sig.String()).Msg("Received signal, initiating graceful shutdown")
		}

		if err := dm.Stop(); err != nil {
			if dm.logger != nil {
				dm.logger.Error().Err(err).Msg("Error during daemon shutdown")
			}
		}

		// Give some time for cleanup
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}()
}

// SetCertificateWatcher sets the certificate watcher for automatic cert reloading
func (dm *DaemonManager) SetCertificateWatcher(cw *pki.CertificateWatcher) {
	dm.mutex.Lock()
	defer dm.mutex.Unlock()
	dm.certificateWatcher = cw
}

// StopCertificateWatcher stops the certificate watcher when daemon shuts down
func (dm *DaemonManager) StopCertificateWatcher() error {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()

	if dm.certificateWatcher != nil {
		return dm.certificateWatcher.Stop()
	}
	return nil
}

// Check if the daemon is running
func IsDaemonRunning() bool {
	return GetDaemonManager().IsRunning()
}
