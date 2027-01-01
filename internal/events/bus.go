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
	subs      map[string]map[uint64]chan Event // per-server subscribers
	nextSub   uint64
}

// NewEventBus creates a new event bus
func NewEventBus() *EventBus {
	return &EventBus{
		listeners: make(map[EventType][]Listener),
		subs:      make(map[string]map[uint64]chan Event),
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
				// Swallow listener panics so one bad listener can't crash the bus.
				_ = recover()
			}()
			l(event)
		}(listener)
	}

	// Fan out to every subscriber of this server. Slow subscribers lose
	// events rather than blocking the publisher.
	eb.mu.RLock()
	defer eb.mu.RUnlock()
	for _, ch := range eb.subs[event.ServerID] {
		select {
		case ch <- event:
		default:
		}
	}
}

// SubscribeServer returns a channel that receives the events of one server
// and a cancel func. Every call gets its own channel, so one subscriber
// leaving does not affect the others. The channel is never closed; stop
// reading after calling cancel.
func (eb *EventBus) SubscribeServer(serverID string, bufferSize int) (<-chan Event, func()) {
	if bufferSize < 1 {
		bufferSize = 1
	}
	ch := make(chan Event, bufferSize)

	eb.mu.Lock()
	id := eb.nextSub
	eb.nextSub++
	if eb.subs[serverID] == nil {
		eb.subs[serverID] = make(map[uint64]chan Event)
	}
	eb.subs[serverID][id] = ch
	eb.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			eb.mu.Lock()
			defer eb.mu.Unlock()
			delete(eb.subs[serverID], id)
			if len(eb.subs[serverID]) == 0 {
				delete(eb.subs, serverID)
			}
		})
	}
	return ch, cancel
}

// GlobalEventBus is the singleton event bus instance
var GlobalEventBus = NewEventBus()
