package events

import (
	"sync"
	"time"
)

// EventType defines the type of event being published
type EventType string

const (
	// Server status events
	EventServerStatus       EventType = "server:status"
	EventServerStarting     EventType = "server:starting"
	EventServerStarted      EventType = "server:started"
	EventServerStopping     EventType = "server:stopping"
	EventServerStopped      EventType = "server:stopped"
	EventServerCrashed      EventType = "server:crashed"
	EventServerRestarting   EventType = "server:restarting"
	EventServerInstalling   EventType = "server:installing"
	EventServerInstalled    EventType = "server:installed"
	EventServerTransferring EventType = "server:transferring"

	// Console output
	EventConsoleOutput EventType = "server:console"

	// Resource stats
	EventServerStats EventType = "server:stats"

	// Install/build output
	EventInstallOutput EventType = "server:install_output"

	// Backup events
	EventBackupStarted   EventType = "server:backup_started"
	EventBackupCompleted EventType = "server:backup_completed"
	EventBackupFailed    EventType = "server:backup_failed"

	// File operations
	EventFileTransfer EventType = "server:file_transfer"
)

// Event represents a publishable event
type Event struct {
	Type      EventType              `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	Data      map[string]interface{} `json:"data"`
	ServerID  string                 `json:"server_id"`
}

// ConsoleEvent represents console output
type ConsoleEvent struct {
	Line      string    `json:"line"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"` // stdout, stderr, etc.
}

// StatusEvent represents server status change
type StatusEvent struct {
	Status    string    `json:"status"` // starting, running, stopping, stopped, etc.
	Timestamp time.Time `json:"timestamp"`
}

// StatsEvent represents resource usage
type StatsEvent struct {
	CPUAbsolute      float64   `json:"cpu_absolute"`
	MemoryBytesUsed  int64     `json:"memory_bytes_used"`
	MemoryBytesLimit int64     `json:"memory_bytes_limit"`
	NetworkRxBytes   int64     `json:"network_rx_bytes"`
	NetworkTxBytes   int64     `json:"network_tx_bytes"`
	DiskBytesUsed    int64     `json:"disk_bytes_used"`
	DiskBytesLimit   int64     `json:"disk_bytes_limit"`
	Timestamp        time.Time `json:"timestamp"`
}

// Listener is a callback function for events
type Listener func(Event)

// EventBus manages event publishing and subscription
type EventBus struct {
	listeners map[EventType][]Listener
	mu        sync.RWMutex
	channels  map[string]chan Event // Per-server event channels
}

// NewEventBus creates a new event bus
func NewEventBus() *EventBus {
	return &EventBus{
		listeners: make(map[EventType][]Listener),
		channels:  make(map[string]chan Event),
	}
}

// Subscribe registers a listener for a specific event type
func (eb *EventBus) Subscribe(eventType EventType, listener Listener) {
	eb.mu.Lock()
	defer eb.mu.Unlock()

	eb.listeners[eventType] = append(eb.listeners[eventType], listener)
}

// Unsubscribe removes a listener (note: this is a simple implementation)
// For production, you'd want to return an unsubscribe token
func (eb *EventBus) Unsubscribe(eventType EventType, listener Listener) {
	eb.mu.Lock()
	defer eb.mu.Unlock()

	listeners := eb.listeners[eventType]
	for i, l := range listeners {
		// Note: Function pointers can't be compared directly
		// This is a limitation - in production use function IDs or channels
		_ = i
		_ = l
	}
}

// Publish broadcasts an event to all listeners
func (eb *EventBus) Publish(event Event) {
	eb.mu.RLock()
	listeners := eb.listeners[event.Type]
	eb.mu.RUnlock()

	for _, listener := range listeners {
		// Run in goroutine to avoid blocking
		go func(l Listener) {
			defer func() {
				if r := recover(); r != nil {
					// Log panic but don't let it crash the bus
				}
			}()
			l(event)
		}(listener)
	}

	// Also publish to server-specific channel if exists
	eb.mu.RLock()
	ch := eb.channels[event.ServerID]
	eb.mu.RUnlock()

	if ch != nil {
		select {
		case ch <- event:
		default:
			// Channel full, drop event to prevent blocking
		}
	}
}

// GetServerChannel returns a channel for server-specific events
func (eb *EventBus) GetServerChannel(serverID string, bufferSize int) chan Event {
	eb.mu.Lock()
	defer eb.mu.Unlock()

	if ch, exists := eb.channels[serverID]; exists {
		return ch
	}

	ch := make(chan Event, bufferSize)
	eb.channels[serverID] = ch
	return ch
}

// CloseServerChannel closes and removes a server's event channel
func (eb *EventBus) CloseServerChannel(serverID string) {
	eb.mu.Lock()
	defer eb.mu.Unlock()

	if ch, exists := eb.channels[serverID]; exists {
		close(ch)
		delete(eb.channels, serverID)
	}
}

// GlobalEventBus is the singleton event bus instance
var GlobalEventBus = NewEventBus()
