package event

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBus(t *testing.T) {
	bus := NewBus(16)
	require.NotNil(t, bus)
	assert.Equal(t, 16, bus.bufferSize)
	assert.NotNil(t, bus.subscribers)
}

func TestBus_SubscribeAndPublish(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	ch := bus.Subscribe(EventProbeCompleted)
	require.NotNil(t, ch)

	evt := Event{
		Type:      EventProbeCompleted,
		Timestamp: time.Now(),
		Data:      map[string]string{"service_id": "svc-1"},
	}

	bus.Publish(evt)

	select {
	case received := <-ch:
		assert.Equal(t, EventProbeCompleted, received.Type)
		assert.Equal(t, evt.Data, received.Data)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestBus_FanOut(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	// Subscribe three listeners to the same event type.
	ch1 := bus.Subscribe(EventServiceDown)
	ch2 := bus.Subscribe(EventServiceDown)
	ch3 := bus.Subscribe(EventServiceDown)

	evt := Event{
		Type:      EventServiceDown,
		Timestamp: time.Now(),
		Data:      "test-payload",
	}

	bus.Publish(evt)

	for i, ch := range []<-chan Event{ch1, ch2, ch3} {
		select {
		case received := <-ch:
			assert.Equal(t, EventServiceDown, received.Type, "subscriber %d", i)
			assert.Equal(t, "test-payload", received.Data, "subscriber %d", i)
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d: timed out waiting for event", i)
		}
	}
}

func TestBus_MultipleEventTypes(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	chDown := bus.Subscribe(EventServiceDown)
	chUp := bus.Subscribe(EventServiceUp)

	bus.Publish(Event{Type: EventServiceDown, Timestamp: time.Now(), Data: "down"})
	bus.Publish(Event{Type: EventServiceUp, Timestamp: time.Now(), Data: "up"})

	select {
	case evt := <-chDown:
		assert.Equal(t, "down", evt.Data)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for down event")
	}

	select {
	case evt := <-chUp:
		assert.Equal(t, "up", evt.Data)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for up event")
	}

	// Ensure each channel only gets its own event type.
	select {
	case <-chDown:
		t.Fatal("chDown received unexpected extra event")
	case <-time.After(50 * time.Millisecond):
		// expected
	}
}

func TestBus_NonBlockingPublish(t *testing.T) {
	// Buffer size of 1; subscriber does not consume events.
	bus := NewBus(1)
	defer bus.Close()

	ch := bus.Subscribe(EventProbeCompleted)

	// Fill the buffer.
	bus.Publish(Event{Type: EventProbeCompleted, Timestamp: time.Now(), Data: "first"})

	// This second publish should not block even though the channel is full.
	done := make(chan struct{})
	go func() {
		bus.Publish(Event{Type: EventProbeCompleted, Timestamp: time.Now(), Data: "second"})
		close(done)
	}()

	select {
	case <-done:
		// Non-blocking publish succeeded.
	case <-time.After(time.Second):
		t.Fatal("Publish blocked on full subscriber channel")
	}

	// Only the first event should be in the channel.
	evt := <-ch
	assert.Equal(t, "first", evt.Data)
}

func TestBus_Unsubscribe(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	ch := bus.Subscribe(EventProbeCompleted)
	bus.Unsubscribe(EventProbeCompleted, ch)

	// Publishing after unsubscribe should not deliver events.
	bus.Publish(Event{Type: EventProbeCompleted, Timestamp: time.Now(), Data: "after-unsub"})

	// Channel should be closed.
	_, ok := <-ch
	assert.False(t, ok, "channel should be closed after unsubscribe")
}

func TestBus_UnsubscribeNonExistent(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	// Unsubscribing a channel that was never subscribed should not panic.
	other := make(chan Event, 16)
	bus.Unsubscribe(EventProbeCompleted, other)
}

func TestBus_Close(t *testing.T) {
	bus := NewBus(16)

	ch1 := bus.Subscribe(EventProbeCompleted)
	ch2 := bus.Subscribe(EventServiceDown)

	bus.Close()

	// All channels should be closed.
	_, ok1 := <-ch1
	assert.False(t, ok1, "ch1 should be closed")
	_, ok2 := <-ch2
	assert.False(t, ok2, "ch2 should be closed")

	// Publishing after close should be a no-op (not panic).
	bus.Publish(Event{Type: EventProbeCompleted, Timestamp: time.Now()})
}

func TestBus_ConcurrentAccess(t *testing.T) {
	bus := NewBus(256)
	defer bus.Close()

	const numGoroutines = 50
	const numEvents = 100

	var wg sync.WaitGroup

	// Concurrently subscribe, publish, and unsubscribe.
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch := bus.Subscribe(EventProbeCompleted)
			for j := 0; j < numEvents; j++ {
				bus.Publish(Event{
					Type:      EventProbeCompleted,
					Timestamp: time.Now(),
					Data:      j,
				})
			}
			// Drain some events.
			for range 10 {
				select {
				case <-ch:
				default:
				}
			}
			bus.Unsubscribe(EventProbeCompleted, ch)
		}()
	}

	wg.Wait()
}

func TestBus_PublishToNoSubscribers(t *testing.T) {
	bus := NewBus(16)
	defer bus.Close()

	// Publishing without any subscribers should not panic.
	bus.Publish(Event{Type: EventServiceUp, Timestamp: time.Now(), Data: "no-sub"})
}
