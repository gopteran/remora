package containers

import (
	"context"
	"io"
)

// ProcessState represents the state of a running process
type ProcessState string

const (
	ProcessStopped  ProcessState = "stopped"
	ProcessRunning  ProcessState = "running"
	ProcessStopping ProcessState = "stopping"
)

// Environment defines the interface for executing server processes
// This abstraction allows switching between Docker, Podman, containerd, etc.
type Environment interface {
	// Start starts the server process
	Start(ctx context.Context) error

	// Stop stops the server process with optional timeout
	Stop(ctx context.Context, timeout int) error

	// Kill force-kills the server process
	Kill(ctx context.Context) error

	// Restart restarts the server process
	Restart(ctx context.Context, timeout int) error

	// GetState returns the current state of the process
	GetState(ctx context.Context) (ProcessState, error)

	// GetPID returns the process ID if running
	GetPID(ctx context.Context) (uint32, error)

	// SendSignal sends a signal to the process
	SendSignal(ctx context.Context, signal string) error

	// Write writes data to the process stdin
	Write(ctx context.Context, data []byte) error

	// GetConsole returns a reader for process console output
	GetConsole(ctx context.Context) (io.Reader, error)

	// AttachConsole attaches a callback to receive console output in real-time
	AttachConsole(ctx context.Context, callback ConsoleCallback) error

	// GetStats returns resource usage stats for the process
	GetStats(ctx context.Context) (*Stats, error)

	// Install performs initial setup/installation
	Install(ctx context.Context) error

	// Uninstall performs cleanup
	Uninstall(ctx context.Context) error

	// SetupContainer creates the container/process (implementation specific)
	SetupContainer(ctx context.Context) error

	// DestroyContainer destroys the container/process
	DestroyContainer(ctx context.Context, force bool) error
}

// Stats represents resource usage statistics
type Stats struct {
	CPUAbsolute      float64 // Percentage 0-100
	MemoryBytesUsed  int64   // Bytes
	MemoryBytesLimit int64   // Bytes
	NetworkRxBytes   int64   // Bytes received
	NetworkTxBytes   int64   // Bytes transmitted
	DiskBytesUsed    int64   // Bytes
	Uptime           int64   // Seconds
}

// ConsoleCallback is called when console output is received
type ConsoleCallback func(line string, isStderr bool)

// ProcessConfig contains configuration for the environment
type ProcessConfig struct {
	// Container/Process identifier
	ID string

	// Image to run
	Image string

	// Name/Label
	Name string

	// Environment variables
	Env map[string]string

	// Working directory
	WorkingDir string

	// Mounts (host:container pairs)
	Mounts map[string]string

	// Resource limits
	MemoryLimit int64 // Bytes
	CPULimit    int64 // Nanoseconds
	CPUShares   int64

	// Ports (containerPort:hostPort), TCP
	Ports map[uint16]uint16

	// UDPPorts (containerPort:hostPort), UDP
	UDPPorts map[uint16]uint16

	// BindIP is the host address published ports are bound to.
	// Empty means 0.0.0.0.
	BindIP string

	// StopCommand is written to stdin to stop the process gracefully
	// (e.g. "stop" for Minecraft). Empty means send SIGTERM.
	StopCommand string

	// Command to run
	Command []string

	// Network mode
	Network string

	// User to run as
	User string

	// Additional options
	Options map[string]interface{}
}
