package server

import (
	"context"
	"sync"
	"time"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/containers"
	"github.com/gopteran/remora/pkg/logging"
)

// Server represents a single server instance
type Server struct {
	mu sync.RWMutex

	// Server identification
	ID     string
	UUID   string
	Name   string
	NodeID string

	// Configuration
	Config *ServerConfig

	// Runtime
	Environment containers.Environment
	Logger      logging.LoggerInterface
	EventBus    *events.EventBus

	// State tracking
	State        ProcessState
	ProcessState containers.ProcessState
	StartedAt    time.Time
	StoppedAt    time.Time
	CrashCount   int

	// Context for cancellation
	ctx    context.Context
	cancel context.CancelFunc

	// Channels for events
	powerLock    sync.Mutex
	crashHandler func(*Server)
	consoleOnce  sync.Once

	// Filesystem
	Filesystem *Filesystem
}

// ProcessState represents the server's processing state
type ProcessState string

const (
	ProcessOffline      ProcessState = "offline"
	ProcessOnline       ProcessState = "online"
	ProcessStarting     ProcessState = "starting"
	ProcessStopping     ProcessState = "stopping"
	ProcessRestarting   ProcessState = "restarting"
	ProcessInstalling   ProcessState = "installing"
	ProcessRestoring    ProcessState = "restoring"
	ProcessTransferring ProcessState = "transferring"
)

// ServerConfig holds server configuration
type ServerConfig struct {
	UUID          string                `json:"uuid"`
	Identifier    string                `json:"identifier"`
	Name          string                `json:"name"`
	Owner         string                `json:"owner"`
	Description   string                `json:"description"`
	Memory        int64                 `json:"memory"`    // MB
	Swap          int64                 `json:"swap"`      // MB
	Disk          int64                 `json:"disk"`      // MB
	CPULimit      int64                 `json:"cpu_limit"` // 0-100
	IOLimit       int64                 `json:"io_limit"`
	Image         string                `json:"image"`
	Startup       string                `json:"startup"`
	Command       string                `json:"command"`
	StopCommand   string                `json:"stop_command,omitempty"` // written to stdin to stop gracefully
	Ports         []PortMapping         `json:"ports"`
	Environment   map[string]string     `json:"environment"`
	Features      []string              `json:"features"`
	FileDirectory string                `json:"file_directory"`
	Install       *InstallConfiguration `json:"install,omitempty"`
	EggID         string                `json:"egg_id,omitempty"`
	Build         *BuildConfiguration   `json:"build,omitempty"`
	Suspended     bool                  `json:"suspended"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

// PortMapping represents a port mapping
type PortMapping struct {
	Internal int    `json:"internal"`
	External int    `json:"external"`
	Protocol string `json:"protocol"` // tcp, udp
}

// InstallConfiguration represents installation settings
type InstallConfiguration struct {
	Shell   string `json:"shell"`
	Entry   string `json:"entry"`
	Script  string `json:"script"`
	Failed  bool   `json:"failed"`
	Updated bool   `json:"updated"`
}

// BuildConfiguration represents build/deployment settings
type BuildConfiguration struct {
	MemoryLimit int64            `json:"memory_limit,omitempty"`
	CPULimit    int64            `json:"cpu_limit,omitempty"`
	IOLimit     int64            `json:"io_limit,omitempty"`
	DiskSpace   int64            `json:"disk_space,omitempty"`
	Ports       []PortAllocation `json:"ports,omitempty"`
}

// PortAllocation represents a port allocation
type PortAllocation struct {
	ID       string `json:"id"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Assigned bool   `json:"assigned"`
}

// Filesystem represents server file operations
type Filesystem struct {
	BasePath   string
	DiskLimit  int64 // bytes
	DiskUsed   int64 // bytes
	mu         sync.RWMutex
	Directory  string
	Permission int
}

// NewServer creates a new server instance
func NewServer(id string, config *ServerConfig, env containers.Environment, logger logging.LoggerInterface, eventBus *events.EventBus) *Server {
	ctx, cancel := context.WithCancel(context.Background())

	server := &Server{
		ID:          id,
		UUID:        config.UUID,
		Name:        config.Name,
		Config:      config,
		Environment: env,
		Logger:      logger,
		EventBus:    eventBus,
		State:       ProcessOffline,
		ctx:         ctx,
		cancel:      cancel,
		Filesystem: &Filesystem{
			BasePath:  config.FileDirectory,
			DiskLimit: config.Disk * 1024 * 1024, // Convert MB to bytes
		},
	}

	return server
}

// Start starts the server
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.State != ProcessOffline {
		s.mu.Unlock()
		return ErrServerAlreadyRunning
	}
	s.State = ProcessStarting
	s.mu.Unlock()

	s.publishEvent(events.EventServerStarting, map[string]interface{}{})

	var attachErr error
	s.consoleOnce.Do(func() { attachErr = s.forwardConsole() })
	if attachErr != nil {
		s.mu.Lock()
		s.State = ProcessOffline
		s.mu.Unlock()
		return attachErr
	}

	if err := s.Environment.Start(ctx); err != nil {
		s.mu.Lock()
		s.State = ProcessOffline
		s.mu.Unlock()
		s.publishEvent(events.EventServerStarted, map[string]interface{}{"error": err.Error()})
		return err
	}

	s.mu.Lock()
	s.State = ProcessOnline
	s.StartedAt = time.Now()
	s.CrashCount = 0
	s.mu.Unlock()

	s.publishEvent(events.EventServerStarted, map[string]interface{}{
		"started_at": s.StartedAt,
	})

	// Start monitoring for crashes
	go s.monitorCrashes()

	return nil
}

// forwardConsole publishes every console line on the event bus for as long
// as the server lives.
func (s *Server) forwardConsole() error {
	return s.Environment.AttachConsole(s.ctx, func(line string, isStderr bool) {
		source := "stdout"
		if isStderr {
			source = "stderr"
		}
		s.publishEvent(events.EventConsoleOutput, map[string]interface{}{
			"line":   line,
			"source": source,
		})
	})
}

// Stop stops the server gracefully
func (s *Server) Stop(ctx context.Context, timeout int) error {
	s.powerLock.Lock()
	defer s.powerLock.Unlock()

	s.mu.Lock()
	if s.State == ProcessOffline {
		s.mu.Unlock()
		return ErrServerNotRunning
	}
	s.State = ProcessStopping
	s.mu.Unlock()

	s.publishEvent(events.EventServerStopping, map[string]interface{}{})

	if err := s.Environment.Stop(ctx, timeout); err != nil {
		return err
	}

	s.mu.Lock()
	s.State = ProcessOffline
	s.StoppedAt = time.Now()
	s.mu.Unlock()

	s.publishEvent(events.EventServerStopped, map[string]interface{}{
		"stopped_at": s.StoppedAt,
	})

	return nil
}

// Kill force kills the server
func (s *Server) Kill(ctx context.Context) error {
	s.powerLock.Lock()
	defer s.powerLock.Unlock()

	s.mu.Lock()
	s.State = ProcessStopping
	s.mu.Unlock()

	if err := s.Environment.Kill(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	s.State = ProcessOffline
	s.StoppedAt = time.Now()
	s.mu.Unlock()

	return nil
}

// Restart restarts the server
func (s *Server) Restart(ctx context.Context, timeout int) error {
	s.powerLock.Lock()
	defer s.powerLock.Unlock()

	s.mu.Lock()
	s.State = ProcessRestarting
	s.mu.Unlock()

	s.publishEvent(events.EventServerRestarting, map[string]interface{}{})

	if err := s.Environment.Stop(ctx, timeout); err != nil {
		return err
	}

	if err := s.Environment.Start(ctx); err != nil {
		s.mu.Lock()
		s.State = ProcessOffline
		s.mu.Unlock()
		return err
	}

	s.mu.Lock()
	s.State = ProcessOnline
	s.StartedAt = time.Now()
	s.mu.Unlock()

	s.publishEvent(events.EventServerStarted, map[string]interface{}{
		"restarted_at": s.StartedAt,
	})

	return nil
}

// WriteToConsole writes data to the server's console/stdin
func (s *Server) WriteToConsole(ctx context.Context, data []byte) error {
	return s.Environment.Write(ctx, data)
}

// GetState returns the current state
func (s *Server) GetState() ProcessState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.State
}

// monitorCrashes monitors the process for crashes
func (s *Server) monitorCrashes() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			state, err := s.Environment.GetState(s.ctx)
			if err != nil {
				continue
			}

			s.mu.RLock()
			wasRunning := s.State == ProcessOnline
			s.mu.RUnlock()

			if state == containers.ProcessStopped && wasRunning {
				s.mu.Lock()
				s.CrashCount++
				s.State = ProcessOffline
				s.StoppedAt = time.Now()
				s.mu.Unlock()

				s.publishEvent(events.EventServerCrashed, map[string]interface{}{
					"crash_count": s.CrashCount,
				})

				// Call crash handler if set
				if s.crashHandler != nil {
					s.crashHandler(s)
				}
			}
		}
	}
}

// publishEvent publishes an event to the event bus
func (s *Server) publishEvent(eventType events.EventType, data map[string]interface{}) {
	if s.EventBus == nil {
		return
	}

	event := events.Event{
		Type:      eventType,
		Timestamp: time.Now(),
		Data:      data,
		ServerID:  s.UUID,
	}

	s.EventBus.Publish(event)
}

// Close cleans up the server
func (s *Server) Close() error {
	s.cancel()
	return s.Environment.DestroyContainer(context.Background(), true)
}
