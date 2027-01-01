package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	containers "github.com/gopteran/remora/pkg/containers"
)

// consoleBufferLines is how many recent console lines are kept for late attachers.
const consoleBufferLines = 1000

// DockerEnvironment implements the containers.Environment interface using Docker
type DockerEnvironment struct {
	client *client.Client
	config *containers.ProcessConfig

	mu          sync.Mutex
	containerID string
	attach      *client.HijackedResponse
	listeners   map[int]containers.ConsoleCallback
	nextID      int
	buffer      []string
	partial     [2]string // unfinished line per stream (stdout, stderr)
}

// NewDockerEnvironment creates a new Docker-based environment
func NewDockerEnvironment(_ context.Context, config *containers.ProcessConfig) (*DockerEnvironment, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &DockerEnvironment{
		client:    cli,
		config:    config,
		listeners: make(map[int]containers.ConsoleCallback),
	}, nil
}

func (de *DockerEnvironment) id() string {
	de.mu.Lock()
	defer de.mu.Unlock()
	return de.containerID
}

// Start attaches to the container and starts it. Attaching first means no
// early console output is lost, and stdin stays available for Write.
func (de *DockerEnvironment) Start(ctx context.Context) error {
	id := de.id()
	if id == "" {
		return fmt.Errorf("container not set up - call SetupContainer first")
	}

	if err := de.attachStreams(id); err != nil {
		return err
	}

	if _, err := de.client.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		de.detach()
		return fmt.Errorf("failed to start container: %w", err)
	}
	return nil
}

// attachStreams opens one long-lived attach (stdin+stdout+stderr) and pumps
// the demultiplexed output to the console listeners.
func (de *DockerEnvironment) attachStreams(id string) error {
	de.mu.Lock()
	if de.attach != nil {
		de.mu.Unlock()
		return nil
	}
	de.mu.Unlock()

	// The attach must outlive the Start request context.
	hijack, err := de.client.ContainerAttach(context.Background(), id, client.ContainerAttachOptions{
		Stream: true,
		Stdin:  true,
		Stdout: true,
		Stderr: true,
	})
	if err != nil {
		return fmt.Errorf("failed to attach to container: %w", err)
	}

	de.mu.Lock()
	de.attach = &hijack.HijackedResponse
	de.mu.Unlock()

	go func() {
		out := &lineWriter{env: de, stderr: false}
		errw := &lineWriter{env: de, stderr: true}
		_, _ = stdcopy.StdCopy(out, errw, hijack.Reader)
		out.flush()
		errw.flush()
		de.mu.Lock()
		if de.attach == &hijack.HijackedResponse {
			de.attach = nil
		}
		de.mu.Unlock()
		hijack.Close()
	}()
	return nil
}

func (de *DockerEnvironment) detach() {
	de.mu.Lock()
	a := de.attach
	de.attach = nil
	de.mu.Unlock()
	if a != nil {
		a.Close()
	}
}

// emit stores a finished line and hands it to all listeners.
func (de *DockerEnvironment) emit(line string, isStderr bool) {
	de.mu.Lock()
	de.buffer = append(de.buffer, line)
	if len(de.buffer) > consoleBufferLines {
		de.buffer = de.buffer[len(de.buffer)-consoleBufferLines:]
	}
	cbs := make([]containers.ConsoleCallback, 0, len(de.listeners))
	for _, cb := range de.listeners {
		cbs = append(cbs, cb)
	}
	de.mu.Unlock()

	for _, cb := range cbs {
		cb(line, isStderr)
	}
}

// lineWriter splits a stream into lines.
type lineWriter struct {
	env    *DockerEnvironment
	stderr bool
}

func (w *lineWriter) idx() int {
	if w.stderr {
		return 1
	}
	return 0
}

func (w *lineWriter) Write(p []byte) (int, error) {
	i := w.idx()
	w.env.mu.Lock()
	data := w.env.partial[i] + string(p)
	w.env.mu.Unlock()

	var lines []string
	for {
		nl := strings.IndexByte(data, '\n')
		if nl < 0 {
			break
		}
		lines = append(lines, strings.TrimSuffix(data[:nl], "\r"))
		data = data[nl+1:]
	}
	w.env.mu.Lock()
	w.env.partial[i] = data
	w.env.mu.Unlock()

	for _, l := range lines {
		w.env.emit(l, w.stderr)
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	i := w.idx()
	w.env.mu.Lock()
	rest := w.env.partial[i]
	w.env.partial[i] = ""
	w.env.mu.Unlock()
	if rest != "" {
		w.env.emit(rest, w.stderr)
	}
}

// Stop stops the container gracefully. If the process config has a stop
// command it is written to stdin first and the container gets `timeout`
// seconds to exit before Docker's SIGTERM/SIGKILL fallback.
func (de *DockerEnvironment) Stop(ctx context.Context, timeout int) error {
	id := de.id()
	if id == "" {
		return fmt.Errorf("container not set up")
	}

	if cmd := de.config.StopCommand; cmd != "" {
		if err := de.Write(ctx, []byte(cmd+"\n")); err == nil {
			waitCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
			wait := de.client.ContainerWait(waitCtx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
			select {
			case <-wait.Result:
				cancel()
				return nil
			case waitErr := <-wait.Error:
				_ = waitErr // wait failed or timed out: fall back to Docker stop
			}
			cancel()
		}
	}

	stopTimeout := timeout
	if _, err := de.client.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &stopTimeout}); err != nil {
		return fmt.Errorf("failed to stop container: %w", err)
	}
	return nil
}

// Kill force-kills the container
func (de *DockerEnvironment) Kill(ctx context.Context) error {
	id := de.id()
	if id == "" {
		return fmt.Errorf("container not set up")
	}

	if _, err := de.client.ContainerKill(ctx, id, client.ContainerKillOptions{Signal: "SIGKILL"}); err != nil {
		return fmt.Errorf("failed to kill container: %w", err)
	}
	return nil
}

// Restart restarts the container
func (de *DockerEnvironment) Restart(ctx context.Context, timeout int) error {
	if err := de.Stop(ctx, timeout); err != nil {
		return err
	}
	return de.Start(ctx)
}

// GetState returns the current state of the container
func (de *DockerEnvironment) GetState(ctx context.Context) (containers.ProcessState, error) {
	id := de.id()
	if id == "" {
		return containers.ProcessStopped, nil
	}

	res, err := de.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return containers.ProcessStopped, err
	}
	inspect := res.Container

	if inspect.State.Running {
		return containers.ProcessRunning, nil
	}
	return containers.ProcessStopped, nil
}

// GetPID returns the process ID if running
func (de *DockerEnvironment) GetPID(ctx context.Context) (uint32, error) {
	id := de.id()
	if id == "" {
		return 0, fmt.Errorf("container not set up")
	}

	res, err := de.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return 0, err
	}
	inspect := res.Container

	//gosec:disable G115 -- PIDs are capped well below MaxUint32 by the kernel
	return uint32(inspect.State.Pid), nil
}

// SendSignal sends a signal to the container
func (de *DockerEnvironment) SendSignal(ctx context.Context, signal string) error {
	id := de.id()
	if id == "" {
		return fmt.Errorf("container not set up")
	}

	_, err := de.client.ContainerKill(ctx, id, client.ContainerKillOptions{Signal: signal})
	return err
}

// Write writes data to the container stdin through the long-lived attach.
func (de *DockerEnvironment) Write(_ context.Context, data []byte) error {
	de.mu.Lock()
	a := de.attach
	de.mu.Unlock()
	if a == nil {
		return fmt.Errorf("container is not running")
	}

	_, err := a.Conn.Write(data)
	return err
}

// GetConsole returns the most recent console lines (stdout and stderr
// interleaved in arrival order), one per line.
func (de *DockerEnvironment) GetConsole(_ context.Context) (io.Reader, error) {
	if de.id() == "" {
		return nil, fmt.Errorf("container not set up")
	}
	de.mu.Lock()
	defer de.mu.Unlock()
	var sb strings.Builder
	for _, l := range de.buffer {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	return strings.NewReader(sb.String()), nil
}

// AttachConsole registers a callback that receives each console line until
// ctx is cancelled.
func (de *DockerEnvironment) AttachConsole(ctx context.Context, callback containers.ConsoleCallback) error {
	if de.id() == "" {
		return fmt.Errorf("container not set up")
	}

	de.mu.Lock()
	n := de.nextID
	de.nextID++
	de.listeners[n] = callback
	de.mu.Unlock()

	go func() {
		<-ctx.Done()
		de.mu.Lock()
		delete(de.listeners, n)
		de.mu.Unlock()
	}()
	return nil
}

// GetStats returns resource usage stats
func (de *DockerEnvironment) GetStats(ctx context.Context) (*containers.Stats, error) {
	id := de.id()
	if id == "" {
		return nil, fmt.Errorf("container not set up")
	}

	stats, err := de.client.ContainerStats(ctx, id, client.ContainerStatsOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}
	defer func() { _ = stats.Body.Close() }()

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

	inspectRes, _ := de.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	inspect := inspectRes.Container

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
	exposed, bindings, err := portSets(de.config)
	if err != nil {
		return err
	}

	cfg := &container.Config{
		Image:        de.config.Image,
		Cmd:          de.config.Command,
		Env:          envMapToSlice(de.config.Env),
		WorkingDir:   de.config.WorkingDir,
		User:         de.config.User,
		ExposedPorts: exposed,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		OpenStdin:    true,
		StdinOnce:    false,
		Tty:          false,
	}

	hostCfg := &container.HostConfig{
		Resources: container.Resources{
			Memory:            de.config.MemoryLimit,
			MemoryReservation: de.config.MemoryLimit / 2,
		},
		NetworkMode:   container.NetworkMode(de.config.Network),
		Binds:         mountsToBinds(de.config.Mounts),
		PortBindings:  bindings,
		RestartPolicy: container.RestartPolicy{Name: "no"},
		AutoRemove:    false,
	}

	resp, err := de.client.ContainerCreate(ctx, client.ContainerCreateOptions{Config: cfg, HostConfig: hostCfg, Name: de.config.ID})
	if err != nil {
		return fmt.Errorf("failed to create container: %w", err)
	}

	de.mu.Lock()
	de.containerID = resp.ID
	de.mu.Unlock()
	return nil
}

// DestroyContainer removes the Docker container
func (de *DockerEnvironment) DestroyContainer(ctx context.Context, force bool) error {
	id := de.id()
	if id == "" {
		return nil
	}

	de.detach()
	if _, err := de.client.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: force}); err != nil {
		return err
	}
	de.mu.Lock()
	de.containerID = ""
	de.mu.Unlock()
	return nil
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

func portSets(cfg *containers.ProcessConfig) (network.PortSet, network.PortMap, error) {
	if len(cfg.Ports) == 0 && len(cfg.UDPPorts) == 0 {
		return nil, nil, nil
	}
	hostIP := cfg.BindIP
	if hostIP == "" {
		hostIP = "0.0.0.0"
	}
	addr, err := netip.ParseAddr(hostIP)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid bind IP %q: %w", hostIP, err)
	}
	exposed := make(network.PortSet)
	portMap := make(network.PortMap)
	add := func(ports map[uint16]uint16, proto network.IPProtocol) {
		for internal, external := range ports {
			key, ok := network.PortFrom(internal, proto)
			if !ok {
				continue
			}
			exposed[key] = struct{}{}
			portMap[key] = []network.PortBinding{{HostIP: addr, HostPort: fmt.Sprintf("%d", external)}}
		}
	}
	add(cfg.Ports, network.TCP)
	add(cfg.UDPPorts, network.UDP)
	return exposed, portMap, nil
}
