package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/daemon"
	"github.com/gopteran/remora/boilerplates"
	"github.com/gopteran/remora/pkg/logging"
)

// SystemdNotifierInterface defines the interface for systemd notifications
type SystemdNotifierInterface interface {
	NotifyReady() error
	NotifyStatus(status string) error
	NotifyStopping() error
	NotifyWatchdog() error
	GetWatchdogInterval() (time.Duration, error)
}

// SystemdNotifier handles systemd service notifications
type SystemdNotifier struct {
	enabled bool
	logger  *logging.Logger
}

// NewSystemdNotifier creates a new systemd notifier
func NewSystemdNotifier() *SystemdNotifier {
	// Check if we're running under systemd
	enabled, _ := daemon.SdNotify(false, "")
	return &SystemdNotifier{
		enabled: enabled,
		logger:  nil, // Will be set later if needed
	}
}

// SetLogger sets the logger for this notifier
func (s *SystemdNotifier) SetLogger(logger *logging.Logger) {
	s.logger = logger
}

// NotifyReady tells systemd that the service is ready
func (s *SystemdNotifier) NotifyReady() error {
	if !s.enabled {
		if s.logger != nil {
			s.logger.Debug().Msg("Systemd notifications disabled - not running under systemd")
		}
		return nil
	}

	sent, err := daemon.SdNotify(false, daemon.SdNotifyReady)
	if err != nil {
		return fmt.Errorf("failed to notify systemd of readiness: %w", err)
	}

	if sent {
		if s.logger != nil {
			s.logger.Info().Msg("Notified systemd that service is ready")
		}
	} else {
		if s.logger != nil {
			s.logger.Debug().Msg("Systemd notification not sent (not running under systemd)")
		}
	}

	return nil
}

// NotifyStatus sends a status message to systemd
func (s *SystemdNotifier) NotifyStatus(status string) error {
	if !s.enabled {
		return nil
	}

	sent, err := daemon.SdNotify(false, fmt.Sprintf("STATUS=%s", status))
	if err != nil {
		return fmt.Errorf("failed to notify systemd of status: %w", err)
	}

	if sent && s.logger != nil {
		s.logger.Debug().Str("status", status).Msg("Notified systemd of status")
	}

	return nil
}

// NotifyStopping tells systemd that the service is stopping
func (s *SystemdNotifier) NotifyStopping() error {
	if !s.enabled {
		return nil
	}

	sent, err := daemon.SdNotify(false, daemon.SdNotifyStopping)
	if err != nil {
		return fmt.Errorf("failed to notify systemd of stopping: %w", err)
	}

	if sent && s.logger != nil {
		s.logger.Info().Msg("Notified systemd that service is stopping")
	}

	return nil
}

// NotifyWatchdog sends a watchdog ping to systemd
func (s *SystemdNotifier) NotifyWatchdog() error {
	if !s.enabled {
		return nil
	}

	sent, err := daemon.SdNotify(false, daemon.SdNotifyWatchdog)
	if err != nil {
		return fmt.Errorf("failed to send watchdog ping: %w", err)
	}

	if sent && s.logger != nil {
		s.logger.Debug().Msg("Sent watchdog ping to systemd")
	}

	return nil
}

// GetWatchdogInterval returns the systemd watchdog interval
func (s *SystemdNotifier) GetWatchdogInterval() (time.Duration, error) {
	if !s.enabled {
		return 0, nil
	}

	interval, err := daemon.SdWatchdogEnabled(false)
	if err != nil {
		return 0, fmt.Errorf("failed to get watchdog interval: %w", err)
	}

	return interval, nil
}

func (s *SystemdNotifier) CreateService() (bool, error) {
	serviceFile, err := boilerplates.GetFile("remora.service")
	if err != nil {
		return false, fmt.Errorf("failed to get service file: %w", err)
	}

	// Write file contents
	// Usual location is: /etc/systemd/system/
	// But we can be certain using this:

	cmd := exec.Command("systemctl", "show", "-p", "UnitPath")
	out, err := cmd.Output()
	if err != nil {
		panic(err)
	}

	// Convert output to string and trim whitespace
	output := strings.TrimSpace(string(out))
	// Split on '=' to separate key and value
	parts := strings.SplitN(output, "=", 2)
	if len(parts) != 2 {
		panic("unexpected output format")
	}

	// Split the paths by ':' or space (systemd uses spaces)
	paths := strings.Fields(parts[1])

	fmt.Println("Found systemd paths:")
	for _, path := range paths {
		fmt.Println(" -", path)
	}

	firstPath := filepath.Dir(paths[0])
	fmt.Println("Writing to directory", firstPath)

	fileLocation := filepath.Join(firstPath, "remora.service")

	//gosec:disable G306 -- systemd unit files are meant to be world-readable
	err = os.WriteFile(string(fileLocation), []byte(serviceFile), 0644)
	if err != nil {
		return false, fmt.Errorf("failed to write service file: %w", err)
	}

	// Create the service using systemd
	sent, err := daemon.SdNotify(false, daemon.SdNotifyWatchdog)
	if err != nil {
		return false, fmt.Errorf("failed to create systemd service: %w", err)
	}

	if sent && s.logger != nil {
		s.logger.Info().Msg("Created systemd service")
		return true, nil
	}

	return false, nil
}
