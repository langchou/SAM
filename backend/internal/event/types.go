// Package event provides a channel-based publish/subscribe event bus
// for inter-component communication within the SAM system.
package event

import "time"

// EventType represents the type of an event published on the bus.
type EventType string

const (
	// EventProbeCompleted is published when a probe execution finishes.
	EventProbeCompleted EventType = "probe.completed"
	// EventServiceDown is published when a service transitions to down status.
	EventServiceDown EventType = "service.down"
	// EventServiceUp is published when a service transitions to up status.
	EventServiceUp EventType = "service.up"
	// EventHeartbeatRecv is published when a heartbeat is received from a service.
	EventHeartbeatRecv EventType = "heartbeat.received"
	// EventMetricsIngested is published when metrics are ingested into storage.
	EventMetricsIngested EventType = "metrics.ingested"
	// EventAlertFired is published when an alert rule fires.
	EventAlertFired EventType = "alert.fired"
	// EventAlertResolved is published when a previously firing alert is resolved.
	EventAlertResolved EventType = "alert.resolved"
	// EventIncidentCreated is published when a new incident is created.
	EventIncidentCreated EventType = "incident.created"
	// EventIncidentResolved is published when an incident is resolved.
	EventIncidentResolved EventType = "incident.resolved"
	// EventServiceCreated is published when a new service is created via API.
	EventServiceCreated EventType = "service.created"
	// EventServiceUpdated is published when a service is updated via API.
	EventServiceUpdated EventType = "service.updated"
	// EventServiceDeleted is published when a service is deleted via API.
	EventServiceDeleted EventType = "service.deleted"
)

// Event represents a single event published on the bus.
type Event struct {
	Type      EventType `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}
