package events

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEventBus_Integration(t *testing.T) {
	bus := NewEventBus()

	// Track events received
	eventsChan := make(chan Event, 10)

	listener := func(e Event) {
		eventsChan <- e
	}

	// Subscribe to multiple event types
	bus.Subscribe(EventServerStarted, listener)
	bus.Subscribe(EventServerStatus, listener)

	// Publish events
	startedEvent := Event{
		Type:     EventServerStarted,
		ServerID: "test-1",
	}
	bus.Publish(startedEvent)

	statusEvent := Event{
		Type:     EventServerStatus,
		ServerID: "test-1",
	}
	bus.Publish(statusEvent)

	// Verify events received (they may arrive in any order due to async processing)
	receivedTypes := make(map[EventType]bool)

	for i := 0; i < 2; i++ {
		select {
		case e := <-eventsChan:
			receivedTypes[e.Type] = true
		case <-time.After(1 * time.Second):
			t.Fatal("timeout waiting for event")
		}
	}

	assert.True(t, receivedTypes[EventServerStarted], "should have received EventServerStarted")
	assert.True(t, receivedTypes[EventServerStatus], "should have received EventServerStatus")
}
