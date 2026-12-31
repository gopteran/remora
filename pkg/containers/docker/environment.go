package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/docker/go-connections/nat"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	containers "github.com/gopteran/remora/pkg/containers"
)

// DockerEnvironment implements the containers.Environment interface using Docker
type DockerEnvironment struct {
	client       *client.Client
	containerID  string
	config       *containers.ProcessConfig
	ctx          context.Context
	processState containers.ProcessState
}

// NewDockerEnvironment creates a new Docker-based environment
func NewDockerEnvironment(ctx context.Context, config *containers.ProcessConfig) (*DockerEnvironment, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &DockerEnvironment{
		client:       cli,
		config:       config,
		ctx:          ctx,
		processState: containers.ProcessStopped,
	}, nil
}

// Start starts the container
func (de *DockerEnvironment) Start(ctx context.Context) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up - call SetupContainer first")
	}

	if err := de.client.ContainerStart(ctx, de.containerID, container.StartOptions{}); err != nil {
		return fmt.Errorf("failed to start container: %w", err)
	}

	de.processState = containers.ProcessRunning
	return nil
}

// Stop stops the container gracefully
func (de *DockerEnvironment) Stop(ctx context.Context, timeout int) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up")
	}

	stopTimeout := timeout
	if err := de.client.ContainerStop(ctx, de.containerID, container.StopOptions{Timeout: &stopTimeout}); err != nil {
		return fmt.Errorf("failed to stop container: %w", err)
	}

	de.processState = containers.ProcessStopped
	return nil
}

// Kill force-kills the container
func (de *DockerEnvironment) Kill(ctx context.Context) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up")
	}

	if err := de.client.ContainerKill(ctx, de.containerID, "SIGKILL"); err != nil {
		return fmt.Errorf("failed to kill container: %w", err)
	}

	de.processState = containers.ProcessStopped
	return nil
}

// Restart restarts the container
func (de *DockerEnvironment) Restart(ctx context.Context, timeout int) error {
	stopTimeout := timeout
	if err := de.client.ContainerRestart(ctx, de.containerID, container.StopOptions{Timeout: &stopTimeout}); err != nil {
		return fmt.Errorf("failed to restart container: %w", err)
	}

	de.processState = containers.ProcessRunning
	return nil
}

// GetState returns the current state of the container
func (de *DockerEnvironment) GetState(ctx context.Context) (containers.ProcessState, error) {
	if de.containerID == "" {
		return containers.ProcessStopped, nil
	}

	inspect, err := de.client.ContainerInspect(ctx, de.containerID)
	if err != nil {
		return containers.ProcessStopped, nil
	}

	if inspect.State.Running {
		return containers.ProcessRunning, nil
	}
	return containers.ProcessStopped, nil
}

// GetPID returns the process ID if running
func (de *DockerEnvironment) GetPID(ctx context.Context) (uint32, error) {
	if de.containerID == "" {
		return 0, fmt.Errorf("container not set up")
	}

	inspect, err := de.client.ContainerInspect(ctx, de.containerID)
	if err != nil {
		return 0, err
	}

	//gosec:disable G115 -- PIDs are capped well below MaxUint32 by the kernel
	return uint32(inspect.State.Pid), nil
}

// SendSignal sends a signal to the container
func (de *DockerEnvironment) SendSignal(ctx context.Context, signal string) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up")
	}

	return de.client.ContainerKill(ctx, de.containerID, signal)
}

// Write writes data to the container stdin
func (de *DockerEnvironment) Write(ctx context.Context, data []byte) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up")
	}

	hijack, err := de.client.ContainerAttach(ctx, de.containerID, container.AttachOptions{
		Stream: true,
		Stdin:  true,
	})
	if err != nil {
		return fmt.Errorf("failed to attach to container: %w", err)
	}
	defer hijack.Close()

	_, err = hijack.Conn.Write(data)
	return err
}

// GetConsole returns a reader for container console output
func (de *DockerEnvironment) GetConsole(ctx context.Context) (io.Reader, error) {
	if de.containerID == "" {
		return nil, fmt.Errorf("container not set up")
	}

	hijack, err := de.client.ContainerAttach(ctx, de.containerID, container.AttachOptions{
		Stream: true,
		Stdout: true,
		Stderr: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to attach to container: %w", err)
	}

	return hijack.Reader, nil
}

// AttachConsole attaches a callback to receive console output
func (de *DockerEnvironment) AttachConsole(ctx context.Context, callback containers.ConsoleCallback) error {
	if de.containerID == "" {
		return fmt.Errorf("container not set up")
	}

	reader, err := de.GetConsole(ctx)
	if err != nil {
		return err
	}

	go func() {
		data := make([]byte, 4096)
		for {
			select {
			case <-ctx.Done():
				return
			default:
				n, err := reader.Read(data)
				if err != nil && err != io.EOF {
					return
				}
				if n > 0 {
					// Parse Docker's multiplexed output format
					// For simplicity, just forward the data
					callback(string(data[:n]), false)
				}
				if err == io.EOF {
					return
				}
			}
		}
	}()

	return nil
}

// GetStats returns resource usage stats
func (de *DockerEnvironment) GetStats(ctx context.Context) (*containers.Stats, error) {
	if de.containerID == "" {
		return nil, fmt.Errorf("container not set up")
	}

	stats, err := de.client.ContainerStats(ctx, de.containerID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}
	defer stats.Body.Close()

	// Parse Docker stats JSON - note: types.StatsJSON is not directly available
	// So we parse just what we need
	var statData struct {
		MemoryStats struct {
			Usage int64 `json:"usage"`
			Limit int64 `json:"limit"`
		} `json:"memory_stats"`
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemUsage uint64 `json:"system_usage"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemUsage uint64 `json:"system_usage"`
		} `json:"precpu_stats"`
		Networks map[string]struct {
			RxBytes uint64 `json:"rx_bytes"`
			TxBytes uint64 `json:"tx_bytes"`
		} `json:"networks"`
	}

	if err := json.NewDecoder(stats.Body).Decode(&statData); err != nil {
		return nil, fmt.Errorf("failed to decode stats: %w", err)
	}

	inspect, _ := de.client.ContainerInspect(ctx, de.containerID)

	// Calculate CPU percent
	cpuDelta := float64(statData.CPUStats.CPUUsage.TotalUsage - statData.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(statData.CPUStats.SystemUsage - statData.PreCPUStats.SystemUsage)
	cpuPercent := 0.0
	if systemDelta > 0 {
		cpuPercent = (cpuDelta / systemDelta) * 100
	}

	// Sum network stats
	var rxBytes, txBytes int64
	for _, net := range statData.Networks {
		//gosec:disable G115 -- byte counters never get near MaxInt64
		rxBytes += int64(net.RxBytes)
		//gosec:disable G115 -- byte counters never get near MaxInt64
		txBytes += int64(net.TxBytes)
	}

	// Parse started at time
	var uptime int64
	if len(inspect.State.StartedAt) > 0 {
		if t, err := time.Parse(time.RFC3339Nano, inspect.State.StartedAt); err == nil {
			uptime = int64(time.Since(t).Seconds())
		}
	}

	return &containers.Stats{
		CPUAbsolute:      cpuPercent,
		MemoryBytesUsed:  statData.MemoryStats.Usage,
		MemoryBytesLimit: statData.MemoryStats.Limit,
		NetworkRxBytes:   rxBytes,
		NetworkTxBytes:   txBytes,
		DiskBytesUsed:    0, // Docker doesn't provide this easily
		Uptime:           uptime,
	}, nil
}

// Install performs initial setup/installation
func (de *DockerEnvironment) Install(ctx context.Context) error {
	// For server management, installation is usually custom
	// This would be handled by the server application
	return nil
}

// Uninstall performs cleanup
func (de *DockerEnvironment) Uninstall(ctx context.Context) error {
	return de.DestroyContainer(ctx, true)
}

// SetupContainer creates the Docker container
func (de *DockerEnvironment) SetupContainer(ctx context.Context) error {
	// Create container config
	cfg := &container.Config{
		Image:        de.config.Image,
		Cmd:          de.config.Command,
		Env:          envMapToSlice(de.config.Env),
		WorkingDir:   de.config.WorkingDir,
		User:         de.config.User,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		OpenStdin:    true,
		Tty:          false,
	}

	// Create host config
	hostCfg := &container.HostConfig{
		Resources: container.Resources{
			Memory:            de.config.MemoryLimit,
			MemoryReservation: de.config.MemoryLimit / 2,
		},
		NetworkMode:   container.NetworkMode(de.config.Network),
		Binds:         mountsToBinds(de.config.Mounts),
		PortBindings:  portsToExposedPorts(de.config.Ports),
		RestartPolicy: container.RestartPolicy{Name: "no"},
		AutoRemove:    false,
	}

	// Create container
	resp, err := de.client.ContainerCreate(ctx, cfg, hostCfg, nil, nil, de.config.ID)
	if err != nil {
		return fmt.Errorf("failed to create container: %w", err)
	}

	de.containerID = resp.ID
	return nil
}

// DestroyContainer removes the Docker container
func (de *DockerEnvironment) DestroyContainer(ctx context.Context, force bool) error {
	if de.containerID == "" {
		return nil
	}

	opts := container.RemoveOptions{Force: force}
	return de.client.ContainerRemove(ctx, de.containerID, opts)
}

// Helper functions

func envMapToSlice(envMap map[string]string) []string {
	if envMap == nil {
		return nil
	}
	slice := make([]string, 0, len(envMap))
	for k, v := range envMap {
		slice = append(slice, fmt.Sprintf("%s=%s", k, v))
	}
	return slice
}

func mountsToBinds(mounts map[string]string) []string {
	if mounts == nil {
		return nil
	}
	binds := make([]string, 0, len(mounts))
	for src, dst := range mounts {
		binds = append(binds, fmt.Sprintf("%s:%s", src, dst))
	}
	return binds
}

func portsToExposedPorts(ports map[uint16]uint16) nat.PortMap {
	if ports == nil {
		return nil
	}
	portMap := make(nat.PortMap)
	for internal, external := range ports {
		key := nat.Port(fmt.Sprintf("%d/tcp", internal))
		portMap[key] = []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: fmt.Sprintf("%d", external),
			},
		}
	}
	return portMap
}
