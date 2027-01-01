package events

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEventBus_Publish_Subscribe(t *testing.T) {
	bus := NewEventBus()

	eventReceived := make(chan Event, 1)

	bus.Subscribe(EventServerStatus, func(e Event) {
		eventReceived <- e
	})

	testEvent := Event{
		Type:     EventServerStatus,
		ServerID: "test-server",
		Data: map[string]interface{}{
			"status": "online",
		},
	}

	bus.Publish(testEvent)

	select {
	case event := <-eventReceived:
		assert.Equal(t, EventServerStatus, event.Type)
		assert.Equal(t, "test-server", event.ServerID)
	case <-time.After(2 * time.Second):
		t.Fatal("event not received within timeout")
	}
}

func TestEventBus_SubscribeServer(t *testing.T) {
	bus := NewEventBus()

	ch, cancel := bus.SubscribeServer("server-1", 10)
	defer cancel()
	assert.NotNil(t, ch)

	testEvent := Event{
		Type:     EventServerStarted,
		ServerID: "server-1",
	}

	bus.Publish(testEvent)

	select {
	case event := <-ch:
		assert.Equal(t, EventServerStarted, event.Type)
	case <-time.After(2 * time.Second):
		t.Fatal("event not received on server channel")
	}
}

func TestEventBus_SubscribeServerIndependent(t *testing.T) {
	bus := NewEventBus()

	ch1, cancel1 := bus.SubscribeServer("s", 4)
	ch2, cancel2 := bus.SubscribeServer("s", 4)
	defer cancel2()

	// One subscriber leaving must not affect the other.
	cancel1()
	cancel1() // idempotent
	bus.Publish(Event{Type: EventServerStarted, ServerID: "s"})

	select {
	case <-ch2:
	case <-time.After(2 * time.Second):
		t.Fatal("remaining subscriber got no event")
	}
	select {
	case <-ch1:
		t.Fatal("cancelled subscriber still received an event")
	default:
	}
}

func TestEventBus_MultipleSubscribers(t *testing.T) {
	bus := NewEventBus()

	ch1 := make(chan Event, 1)
	ch2 := make(chan Event, 1)

	bus.Subscribe(EventServerStatus, func(e Event) {
		ch1 <- e
	})

	bus.Subscribe(EventServerStatus, func(e Event) {
		ch2 <- e
	})

	testEvent := Event{
		Type: EventServerStatus,
		Data: map[string]interface{}{"status": "running"},
	}

	bus.Publish(testEvent)

	// Both subscribers should receive the event
	select {
	case e1 := <-ch1:
		assert.NotNil(t, e1)
	case <-time.After(1 * time.Second):
		t.Fatal("first subscriber did not receive event")
	}

	select {
	case e2 := <-ch2:
		assert.NotNil(t, e2)
	case <-time.After(1 * time.Second):
		t.Fatal("second subscriber did not receive event")
	}
}

func TestEventBus_BufferedPublishing(t *testing.T) {
	bus := NewEventBus()

	ch := make(chan Event, 50)
	bus.Subscribe(EventServerStatus, func(e Event) {
		ch <- e
	})

	// Publish multiple events
	for i := 0; i < 20; i++ {
		e := Event{
			Type: EventServerStatus,
			Data: map[string]interface{}{"count": i},
		}
		bus.Publish(e)
	}

	// All events should be deliverable
	received := 0
	timeout := time.After(2 * time.Second)
	for {
		select {
		case <-ch:
			received++
			if received == 20 {
				return
			}
		case <-timeout:
			t.Fatalf("expected 20 events, got %d", received)
		}
	}
}
