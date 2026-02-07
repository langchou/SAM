// Package websocket provides WebSocket real-time push functionality
// using a hub pattern for fan-out delivery of events to connected clients.
package websocket

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jonty/sam/internal/event"
)

// Message represents a message sent to WebSocket clients.
type Message struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      any    `json:"data"`
}

// Hub manages a set of connected WebSocket clients and broadcasts
// events received from the event bus to all registered clients.
type Hub struct {
	// Registered clients.
	clients map[*Client]bool

	// Register requests from clients.
	register chan *Client

	// Unregister requests from clients.
	unregister chan *Client

	// Inbound messages from the event bus.
	broadcast chan Message

	eventBus *event.Bus
	logger   *slog.Logger

	mu   sync.RWMutex
	done chan struct{}
}

// NewHub creates a new WebSocket hub.
func NewHub(eventBus *event.Bus, logger *slog.Logger) *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		register:   make(chan *Client, 64),
		unregister: make(chan *Client, 64),
		broadcast:  make(chan Message, 256),
		eventBus:   eventBus,
		logger:     logger,
		done:       make(chan struct{}),
	}
}

// subscribedEventTypes returns the event types the hub listens to.
func subscribedEventTypes() []event.EventType {
	return []event.EventType{
		event.EventProbeCompleted,
		event.EventAlertFired,
		event.EventAlertResolved,
		event.EventIncidentCreated,
		event.EventIncidentResolved,
		event.EventServiceDown,
		event.EventServiceUp,
	}
}

// Run starts the hub. It subscribes to events from the event bus and
// broadcasts them to all connected clients. It blocks until Stop is called.
func (h *Hub) Run() {
	// Subscribe to all relevant event types.
	eventChannels := make(map[event.EventType]<-chan event.Event)
	for _, et := range subscribedEventTypes() {
		eventChannels[et] = h.eventBus.Subscribe(et)
	}

	// Start a goroutine to forward events from the event bus to the broadcast channel.
	go h.forwardEvents(eventChannels)

	h.logger.Info("websocket hub started")

	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()
			h.logger.Debug("websocket client registered", "clients", h.ClientCount())

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
			}
			h.mu.Unlock()
			h.logger.Debug("websocket client unregistered", "clients", h.ClientCount())

		case msg := <-h.broadcast:
			data, err := json.Marshal(msg)
			if err != nil {
				h.logger.Error("failed to marshal broadcast message", "error", err)
				continue
			}

			h.mu.RLock()
			for client := range h.clients {
				select {
				case client.send <- data:
				default:
					// Client send buffer full; schedule removal.
					go func(c *Client) {
						h.unregister <- c
					}(client)
				}
			}
			h.mu.RUnlock()

		case <-h.done:
			// Clean up all clients.
			h.mu.Lock()
			for client := range h.clients {
				close(client.send)
				delete(h.clients, client)
			}
			h.mu.Unlock()
			h.logger.Info("websocket hub stopped")
			return
		}
	}
}

// forwardEvents reads events from the event bus channels and sends them
// to the broadcast channel.
func (h *Hub) forwardEvents(channels map[event.EventType]<-chan event.Event) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		for _, ch := range channels {
			select {
			case evt, ok := <-ch:
				if !ok {
					return
				}
				msg := Message{
					Type:      string(evt.Type),
					Timestamp: evt.Timestamp.Format(time.RFC3339Nano),
					Data:      evt.Data,
				}
				select {
				case h.broadcast <- msg:
				default:
					h.logger.Warn("websocket broadcast channel full, dropping message")
				}
			case <-h.done:
				return
			default:
				continue
			}
		}
		// Small sleep to prevent tight spinning when no events are available.
		select {
		case <-h.done:
			return
		case <-ticker.C:
		}
	}
}

// Stop stops the hub and disconnects all clients.
func (h *Hub) Stop() {
	select {
	case <-h.done:
		// Already stopped.
	default:
		close(h.done)
	}
}

// Register adds a client to the hub.
func (h *Hub) Register(client *Client) {
	h.register <- client
}

// Unregister removes a client from the hub.
func (h *Hub) Unregister(client *Client) {
	h.unregister <- client
}

// Broadcast sends a message to all connected clients.
func (h *Hub) Broadcast(msg Message) {
	select {
	case h.broadcast <- msg:
	default:
		h.logger.Warn("broadcast channel full, dropping message")
	}
}

// ClientCount returns the current number of connected clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
