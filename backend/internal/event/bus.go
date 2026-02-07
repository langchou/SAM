package event

import (
	"log/slog"
	"sync"
)

// Bus is a channel-based publish/subscribe event bus that supports
// fan-out delivery to multiple subscribers per event type.
// Publishing is non-blocking: if a subscriber's channel is full,
// the event is dropped for that subscriber and a warning is logged.
type Bus struct {
	subscribers map[EventType][]chan Event
	mu          sync.RWMutex
	bufferSize  int
	logger      *slog.Logger
	closed      bool
}

// NewBus creates a new event bus. The bufferSize parameter controls the
// capacity of each subscriber channel.
func NewBus(bufferSize int) *Bus {
	return &Bus{
		subscribers: make(map[EventType][]chan Event),
		bufferSize:  bufferSize,
		logger:      slog.Default(),
	}
}

// Subscribe registers a new subscriber for the given event type and returns
// a read-only channel that will receive matching events.
func (b *Bus) Subscribe(eventType EventType) <-chan Event {
	b.mu.Lock()
	defer b.mu.Unlock()

	ch := make(chan Event, b.bufferSize)
	b.subscribers[eventType] = append(b.subscribers[eventType], ch)
	return ch
}

// Unsubscribe removes a subscriber channel for the given event type.
// The channel is closed after removal.
func (b *Bus) Unsubscribe(eventType EventType, ch <-chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	subs := b.subscribers[eventType]
	for i, sub := range subs {
		// Compare the channel identity by converting both to the same type.
		if sub == ch {
			// Remove from slice while preserving order.
			b.subscribers[eventType] = append(subs[:i], subs[i+1:]...)
			close(sub)
			return
		}
	}
}

// Publish sends an event to all subscribers of the event's type.
// Publishing is non-blocking: if a subscriber channel is full, the event
// is dropped for that subscriber and a warning is logged.
func (b *Bus) Publish(evt Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return
	}

	subs := b.subscribers[evt.Type]
	for _, ch := range subs {
		select {
		case ch <- evt:
		default:
			b.logger.Warn("event dropped for slow subscriber",
				"event_type", string(evt.Type),
			)
		}
	}
}

// Close closes all subscriber channels. After Close is called,
// Publish becomes a no-op.
func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.closed = true
	for eventType, subs := range b.subscribers {
		for _, ch := range subs {
			close(ch)
		}
		delete(b.subscribers, eventType)
	}
}
