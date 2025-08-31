package daemon

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// DaemonManager manages the daemon lifecycle
type DaemonManager struct {
	isRunning       bool
	startTime       time.Time
	mutex           sync.RWMutex
	ctx             context.Context
	cancel          context.CancelFunc
	systemdNotifier *SystemdNotifier
}

var daemonManager *DaemonManager
var once sync.Once

// GetDaemonManager returns the singleton daemon manager instance
func GetDaemonManager() *DaemonManager {
	once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		daemonManager = &DaemonManager{
			isRunning:       false,
			ctx:             ctx,
			cancel:          cancel,
			systemdNotifier: NewSystemdNotifier(),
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
		log.Printf("Warning: Failed to notify systemd of startup status: %v", err)
	}

	log.Println("Daemon started successfully")

	// Start watchdog if enabled
	dm.StartWatchdog()

	// Notify systemd that we're ready
	if err := dm.systemdNotifier.NotifyReady(); err != nil {
		log.Printf("Warning: Failed to notify systemd of readiness: %v", err)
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

	// Notify systemd that we're stopping
	if err := dm.systemdNotifier.NotifyStopping(); err != nil {
		log.Printf("Warning: Failed to notify systemd of stopping: %v", err)
	}

	dm.isRunning = false
	dm.cancel()

	log.Println("Daemon stopped successfully")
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
		log.Printf("Failed to get watchdog interval: %v", err)
		return
	}

	if interval == 0 {
		log.Println("Systemd watchdog not enabled")
		return
	}

	log.Printf("Starting systemd watchdog with interval: %v", interval)

	// Send watchdog pings at half the interval to be safe
	ticker := time.NewTicker(interval / 2)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if dm.IsRunning() {
					if err := dm.systemdNotifier.NotifyWatchdog(); err != nil {
						log.Printf("Failed to send watchdog ping: %v", err)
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
		log.Printf("Received signal: %v. Initiating graceful shutdown...", sig)

		if err := dm.Stop(); err != nil {
			log.Printf("Error during daemon shutdown: %v", err)
		}

		// Give some time for cleanup
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}()
}

// Legacy function for backward compatibility
func IsDaemonRunning() bool {
	return GetDaemonManager().IsRunning()
}
