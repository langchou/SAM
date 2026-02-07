package domain

import (
	"errors"
	"time"
)

// IncidentStatus represents the lifecycle state of an incident.
type IncidentStatus string

const (
	// IncidentStatusOpen indicates the incident is new and unhandled.
	IncidentStatusOpen IncidentStatus = "open"
	// IncidentStatusAcknowledged indicates someone is investigating the incident.
	IncidentStatusAcknowledged IncidentStatus = "acknowledged"
	// IncidentStatusResolved indicates the incident has been resolved.
	IncidentStatusResolved IncidentStatus = "resolved"
)

// ValidIncidentStatuses contains all valid incident status values.
var ValidIncidentStatuses = []IncidentStatus{
	IncidentStatusOpen,
	IncidentStatusAcknowledged,
	IncidentStatusResolved,
}

// IsValid checks whether the incident status is a recognized value.
func (s IncidentStatus) IsValid() bool {
	for _, v := range ValidIncidentStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// IncidentSeverity represents the severity level of an incident.
type IncidentSeverity string

const (
	// IncidentSeverityCritical represents a critical-severity incident.
	IncidentSeverityCritical IncidentSeverity = "critical"
	// IncidentSeverityWarning represents a warning-severity incident.
	IncidentSeverityWarning IncidentSeverity = "warning"
	// IncidentSeverityInfo represents an informational incident.
	IncidentSeverityInfo IncidentSeverity = "info"
)

// ValidIncidentSeverities contains all valid incident severity values.
var ValidIncidentSeverities = []IncidentSeverity{
	IncidentSeverityCritical,
	IncidentSeverityWarning,
	IncidentSeverityInfo,
}

// IsValid checks whether the incident severity is a recognized value.
func (s IncidentSeverity) IsValid() bool {
	for _, v := range ValidIncidentSeverities {
		if s == v {
			return true
		}
	}
	return false
}

// IncidentNote represents a timeline entry in an incident.
type IncidentNote struct {
	Timestamp time.Time `json:"timestamp"`
	Author    string    `json:"author"`
	Content   string    `json:"content"`
}

// Incident represents a service disruption event.
type Incident struct {
	ID             string           `json:"id"`
	ServiceID      string           `json:"service_id"`
	AlertRuleID    string           `json:"alert_rule_id,omitempty"`
	Title          string           `json:"title"`
	Status         IncidentStatus   `json:"status"`
	Severity       IncidentSeverity `json:"severity"`
	StartedAt      time.Time        `json:"started_at"`
	AcknowledgedAt *time.Time       `json:"acknowledged_at,omitempty"`
	ResolvedAt     *time.Time       `json:"resolved_at,omitempty"`
	Notes          []IncidentNote   `json:"notes,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// Validate checks incident fields for correctness and returns an error if invalid.
func (i *Incident) Validate() error {
	if i.ServiceID == "" {
		return errors.New("service ID is required")
	}
	if i.Title == "" {
		return errors.New("incident title is required")
	}
	if len(i.Title) > 500 {
		return errors.New("incident title must be 500 characters or fewer")
	}
	if !i.Status.IsValid() {
		return errors.New("invalid incident status")
	}
	if !i.Severity.IsValid() {
		return errors.New("invalid incident severity")
	}
	return nil
}
