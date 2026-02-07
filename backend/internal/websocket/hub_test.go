package websocket

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/event"
)

func newTestHub(t *testing.T) (*Hub, *event.Bus) {
	t.Helper()
	bus := event.NewBus(64)
	logger := newTestLogger()
	hub := NewHub(bus, logger)
	return hub, bus
}

func TestHub_RegisterAndUnregister(t *testing.T) {
	hub, bus := newTestHub(t)
	go hub.Run()
	defer func() {
		hub.Stop()
		bus.Close()
	}()

	// Give the hub time to start.
	time.Sleep(50 * time.Millisecond)

	assert.Equal(t, 0, hub.ClientCount())

	// Create a mock client (no real WebSocket connection).
	client := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}

	hub.Register(client)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 1, hub.ClientCount())

	hub.Unregister(client)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 0, hub.ClientCount())
}

func TestHub_BroadcastToClients(t *testing.T) {
	hub, bus := newTestHub(t)
	go hub.Run()
	defer func() {
		hub.Stop()
		bus.Close()
	}()

	time.Sleep(50 * time.Millisecond)

	// Create two mock clients.
	client1 := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}
	client2 := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}

	hub.Register(client1)
	hub.Register(client2)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 2, hub.ClientCount())

	// Broadcast a message.
	msg := Message{
		Type:      "test.event",
		Timestamp: time.Now().Format(time.RFC3339Nano),
		Data:      map[string]string{"key": "value"},
	}
	hub.Broadcast(msg)

	// Both clients should receive the message.
	for i, client := range []*Client{client1, client2} {
		select {
		case data := <-client.send:
			var received Message
			err := json.Unmarshal(data, &received)
			require.NoError(t, err, "client %d", i)
			assert.Equal(t, "test.event", received.Type, "client %d", i)
		case <-time.After(time.Second):
			t.Fatalf("client %d: timed out waiting for broadcast", i)
		}
	}
}

func TestHub_EventBusForwarding(t *testing.T) {
	hub, bus := newTestHub(t)
	go hub.Run()
	defer func() {
		hub.Stop()
		bus.Close()
	}()

	time.Sleep(50 * time.Millisecond)

	// Create a mock client.
	client := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}
	hub.Register(client)
	time.Sleep(50 * time.Millisecond)

	// Publish an event on the event bus.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data:      map[string]string{"service_id": "svc-1"},
	})

	// The client should receive the forwarded message.
	select {
	case data := <-client.send:
		var msg Message
		err := json.Unmarshal(data, &msg)
		require.NoError(t, err)
		assert.Equal(t, string(event.EventProbeCompleted), msg.Type)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for forwarded event")
	}
}

func TestHub_SlowClientRemoved(t *testing.T) {
	hub, bus := newTestHub(t)
	go hub.Run()
	defer func() {
		hub.Stop()
		bus.Close()
	}()

	time.Sleep(50 * time.Millisecond)

	// Create a client with a very small buffer so it fills quickly.
	slowClient := &Client{
		hub:  hub,
		send: make(chan []byte, 1),
	}
	hub.Register(slowClient)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 1, hub.ClientCount())

	// Fill the client's buffer.
	slowClient.send <- []byte("fill")

	// Broadcast should trigger removal of slow client.
	msg := Message{
		Type:      "test.event",
		Timestamp: time.Now().Format(time.RFC3339Nano),
		Data:      "overflow",
	}
	hub.Broadcast(msg)

	// Wait for the unregister to propagate.
	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, 0, hub.ClientCount())
}

func TestHub_Stop(t *testing.T) {
	hub, bus := newTestHub(t)

	done := make(chan struct{})
	go func() {
		hub.Run()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)

	// Register a client.
	client := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}
	hub.Register(client)
	time.Sleep(50 * time.Millisecond)

	hub.Stop()

	select {
	case <-done:
		// Hub stopped successfully.
	case <-time.After(2 * time.Second):
		t.Fatal("hub did not stop in time")
	}

	bus.Close()
}

func TestHub_MultipleEventTypes(t *testing.T) {
	hub, bus := newTestHub(t)
	go hub.Run()
	defer func() {
		hub.Stop()
		bus.Close()
	}()

	time.Sleep(50 * time.Millisecond)

	client := &Client{
		hub:  hub,
		send: make(chan []byte, sendBufferSize),
	}
	hub.Register(client)
	time.Sleep(50 * time.Millisecond)

	// Publish different event types.
	bus.Publish(event.Event{
		Type:      event.EventServiceDown,
		Timestamp: time.Now(),
		Data:      map[string]string{"service_id": "svc-1"},
	})

	bus.Publish(event.Event{
		Type:      event.EventServiceUp,
		Timestamp: time.Now(),
		Data:      map[string]string{"service_id": "svc-2"},
	})

	// Should receive both events.
	received := 0
	timeout := time.After(2 * time.Second)
	for received < 2 {
		select {
		case data := <-client.send:
			var msg Message
			err := json.Unmarshal(data, &msg)
			require.NoError(t, err)
			assert.Contains(t, []string{
				string(event.EventServiceDown),
				string(event.EventServiceUp),
			}, msg.Type)
			received++
		case <-timeout:
			t.Fatalf("timed out after receiving %d of 2 events", received)
		}
	}
}

func TestMessage_JSON(t *testing.T) {
	msg := Message{
		Type:      "probe.completed",
		Timestamp: "2024-01-01T00:00:00Z",
		Data:      map[string]string{"service_id": "svc-1"},
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	var decoded Message
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)
	assert.Equal(t, msg.Type, decoded.Type)
	assert.Equal(t, msg.Timestamp, decoded.Timestamp)
}

func TestSubscribedEventTypes(t *testing.T) {
	types := subscribedEventTypes()
	assert.Contains(t, types, event.EventProbeCompleted)
	assert.Contains(t, types, event.EventAlertFired)
	assert.Contains(t, types, event.EventAlertResolved)
	assert.Contains(t, types, event.EventServiceDown)
	assert.Contains(t, types, event.EventServiceUp)
	assert.Contains(t, types, event.EventIncidentCreated)
	assert.Contains(t, types, event.EventIncidentResolved)
}
