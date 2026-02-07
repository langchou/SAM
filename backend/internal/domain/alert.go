package domain

import (
	"errors"
	"time"
)

// AlertRuleType defines the kind of alert evaluation logic.
type AlertRuleType string

const (
	// AlertRuleConsecutiveFailure triggers after N consecutive probe failures.
	AlertRuleConsecutiveFailure AlertRuleType = "consecutive_failure"
	// AlertRuleLatencyThreshold triggers when latency exceeds a threshold.
	AlertRuleLatencyThreshold AlertRuleType = "latency_threshold"
	// AlertRuleSLABreach triggers when availability drops below an SLA target.
	AlertRuleSLABreach AlertRuleType = "sla_breach"
)

// ValidAlertRuleTypes contains all valid alert rule type values.
var ValidAlertRuleTypes = []AlertRuleType{
	AlertRuleConsecutiveFailure,
	AlertRuleLatencyThreshold,
	AlertRuleSLABreach,
}

// IsValid checks whether the alert rule type is a recognized value.
func (a AlertRuleType) IsValid() bool {
	for _, v := range ValidAlertRuleTypes {
		if a == v {
			return true
		}
	}
	return false
}

// AlertStatus represents the current state of an alert.
type AlertStatus string

const (
	// AlertStatusOK means the alert condition is not met.
	AlertStatusOK AlertStatus = "ok"
	// AlertStatusFiring means the alert condition is actively triggered.
	AlertStatusFiring AlertStatus = "firing"
	// AlertStatusAcknowledged means someone has acknowledged the alert.
	AlertStatusAcknowledged AlertStatus = "acknowledged"
)

// NotifyChannel defines a notification destination for an alert.
type NotifyChannel struct {
	Type    string `json:"type"`
	URL     string `json:"url,omitempty"`
	Secret  string `json:"secret,omitempty"`
	Channel string `json:"channel,omitempty"`
	Email   string `json:"email,omitempty"`
}

// AlertRule defines a rule for evaluating service conditions and triggering alerts.
type AlertRule struct {
	ID              string            `json:"id"`
	ServiceID       string            `json:"service_id"`
	Name            string            `json:"name"`
	RuleType        AlertRuleType     `json:"rule_type"`
	Config          map[string]any    `json:"config"`
	NotifyChannels  []NotifyChannel   `json:"notify_channels"`
	Cooldown        time.Duration     `json:"cooldown"`
	IsEnabled       bool              `json:"is_enabled"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// Validate checks alert rule fields for correctness and returns an error if invalid.
func (a *AlertRule) Validate() error {
	if a.ServiceID == "" {
		return errors.New("service ID is required")
	}
	if a.Name == "" {
		return errors.New("alert rule name is required")
	}
	if len(a.Name) > 255 {
		return errors.New("alert rule name must be 255 characters or fewer")
	}
	if !a.RuleType.IsValid() {
		return errors.New("invalid alert rule type")
	}
	if a.Config == nil {
		return errors.New("alert rule config is required")
	}
	if a.Cooldown < 0 {
		return errors.New("cooldown must not be negative")
	}
	return nil
}
