package server

import (
	"context"
	"fmt"
	"sync"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/containers"
	"github.com/gopteran/remora/pkg/logging"
)

// Manager manages a collection of servers
type Manager struct {
	mu         sync.RWMutex
	servers    map[string]*Server
	eventBus   *events.EventBus
	logger     logging.LoggerInterface
	envFactory EnvironmentFactory
}

// EnvironmentFactory creates environment instances for servers
type EnvironmentFactory interface {
	CreateEnvironment(ctx context.Context, config *ServerConfig) (containers.Environment, error)
}

// NewManager creates a new server manager
func NewManager(eventBus *events.EventBus, logger logging.LoggerInterface, envFactory EnvironmentFactory) *Manager {
	if eventBus == nil {
		eventBus = events.GlobalEventBus
	}

	return &Manager{
		servers:    make(map[string]*Server),
		eventBus:   eventBus,
		logger:     logger,
		envFactory: envFactory,
	}
}

// Logger returns the manager's logger (may be nil).
func (m *Manager) Logger() logging.LoggerInterface { return m.logger }

// CreateServer creates and registers a new server
func (m *Manager) CreateServer(ctx context.Context, config *ServerConfig) (*Server, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if server already exists
	if _, exists := m.servers[config.UUID]; exists {
		return nil, fmt.Errorf("server %s already exists", config.UUID)
	}

	// Validate configuration
	if err := validateServerConfig(config); err != nil {
		return nil, err
	}

	// Create environment
	env, err := m.envFactory.CreateEnvironment(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create environment: %w", err)
	}

	// Create server instance
	server := NewServer(config.UUID, config, env, m.logger, m.eventBus)

	// Setup container
	if err := env.SetupContainer(ctx); err != nil {
		return nil, fmt.Errorf("failed to setup container: %w", err)
	}

	m.servers[config.UUID] = server

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Created server: %s (%s)", server.Name, server.UUID), logging.NewField("server_uuid", server.UUID))
	}

	return server, nil
}

// GetServer retrieves a server by UUID
func (m *Manager) GetServer(uuid string) (*Server, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	server, exists := m.servers[uuid]
	if !exists {
		return nil, ErrServerNotFound
	}

	return server, nil
}

// AllServers returns all servers
func (m *Manager) AllServers() []*Server {
	m.mu.RLock()
	defer m.mu.RUnlock()

	servers := make([]*Server, 0, len(m.servers))
	for _, s := range m.servers {
		servers = append(servers, s)
	}
	return servers
}

// DeleteServer removes and stops a server
func (m *Manager) DeleteServer(ctx context.Context, uuid string) error {
	m.mu.Lock()
	server, exists := m.servers[uuid]
	if !exists {
		m.mu.Unlock()
		return ErrServerNotFound
	}
	delete(m.servers, uuid)
	m.mu.Unlock()

	// Stop the server if running
	if server.GetState() != ProcessOffline {
		if err := server.Stop(ctx, 10); err != nil {
			m.logger.Error(fmt.Sprintf("Failed to stop server %s: %v", uuid, err), logging.NewField("server_uuid", uuid))
		}
	}

	// Destroy the container
	if err := server.Environment.DestroyContainer(ctx, true); err != nil {
		m.logger.Error(fmt.Sprintf("Failed to destroy container for %s: %v", uuid, err), logging.NewField("server_uuid", uuid))
	}

	// Close the server
	if err := server.Close(); err != nil {
		m.logger.Error(fmt.Sprintf("Failed to close server %s: %v", uuid, err), logging.NewField("server_uuid", uuid))
	}

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Deleted server: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return nil
}

// UpdateServerConfig updates server configuration
func (m *Manager) UpdateServerConfig(uuid string, config *ServerConfig) error {
	m.mu.RLock()
	server, exists := m.servers[uuid]
	m.mu.RUnlock()

	if !exists {
		return ErrServerNotFound
	}

	if err := validateServerConfig(config); err != nil {
		return err
	}

	server.mu.Lock()
	server.Config = config
	server.mu.Unlock()

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Updated server config: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return nil
}

// StartServer starts a server
func (m *Manager) StartServer(ctx context.Context, uuid string) error {
	server, err := m.GetServer(uuid)
	if err != nil {
		return err
	}

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Starting server: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return server.Start(ctx)
}

// StopServer stops a server
func (m *Manager) StopServer(ctx context.Context, uuid string, timeout int) error {
	server, err := m.GetServer(uuid)
	if err != nil {
		return err
	}

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Stopping server: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return server.Stop(ctx, timeout)
}

// RestartServer restarts a server
func (m *Manager) RestartServer(ctx context.Context, uuid string, timeout int) error {
	server, err := m.GetServer(uuid)
	if err != nil {
		return err
	}

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Restarting server: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return server.Restart(ctx, timeout)
}

// KillServer force-kills a server
func (m *Manager) KillServer(ctx context.Context, uuid string) error {
	server, err := m.GetServer(uuid)
	if err != nil {
		return err
	}

	if m.logger != nil {
		m.logger.Info(fmt.Sprintf("Killing server: %s", uuid), logging.NewField("server_uuid", uuid))
	}

	return server.Kill(ctx)
}

// SendConsoleCommand sends a command to the server console
func (m *Manager) SendConsoleCommand(ctx context.Context, uuid, command string) error {
	server, err := m.GetServer(uuid)
	if err != nil {
		return err
	}

	data := append([]byte(command), '\n')
	return server.WriteToConsole(ctx, data)
}

// GetServerState returns the current state of a server
func (m *Manager) GetServerState(uuid string) (ProcessState, error) {
	server, err := m.GetServer(uuid)
	if err != nil {
		return "", err
	}

	return server.GetState(), nil
}

// GetServerStats gets resource usage stats for a server
func (m *Manager) GetServerStats(ctx context.Context, uuid string) (*containers.Stats, error) {
	server, err := m.GetServer(uuid)
	if err != nil {
		return nil, err
	}

	return server.Environment.GetStats(ctx)
}

// CountServers returns the total number of servers
func (m *Manager) CountServers() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.servers)
}

// Close closes all servers and cleans up
func (m *Manager) Close() error {
	m.mu.Lock()
	servers := make([]*Server, 0, len(m.servers))
	for _, s := range m.servers {
		servers = append(servers, s)
	}
	m.servers = make(map[string]*Server)
	m.mu.Unlock()

	for _, server := range servers {
		if err := server.Close(); err != nil {
			m.logger.Error(fmt.Sprintf("Error closing server %s: %v", server.UUID, err))
		}
	}

	return nil
}

// validateServerConfig validates server configuration
func validateServerConfig(config *ServerConfig) error {
	if config.UUID == "" {
		return fmt.Errorf("server UUID is required")
	}
	if config.Name == "" {
		return fmt.Errorf("server name is required")
	}
	if config.Image == "" {
		return fmt.Errorf("server image is required")
	}
	if config.Memory <= 0 {
		return fmt.Errorf("server memory must be positive")
	}
	return nil
}
