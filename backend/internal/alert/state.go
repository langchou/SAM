// Package alert provides the alert engine, state machine, and notification system.
package alert

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/jonty/sam/internal/domain"
)

const (
	// alertKeyPrefix is the Redis key prefix for alert state hashes.
	alertKeyPrefix = "sam:alert:"
)

// AlertState represents the persisted state of an alert rule in Redis.
type AlertState struct {
	Status  domain.AlertStatus `json:"status"`
	FiredAt *time.Time         `json:"fired_at,omitempty"`
	AckedAt *time.Time         `json:"acked_at,omitempty"`
}

// StateMachine manages alert state transitions and persistence in Redis.
type StateMachine struct {
	rdb          redis.Cmdable
	incidentRepo domain.IncidentRepository
	logger       *slog.Logger
}

// NewStateMachine creates a new alert state machine.
func NewStateMachine(rdb redis.Cmdable, incidentRepo domain.IncidentRepository, logger *slog.Logger) *StateMachine {
	return &StateMachine{
		rdb:          rdb,
		incidentRepo: incidentRepo,
		logger:       logger,
	}
}

// GetState retrieves the current alert state from Redis.
func (sm *StateMachine) GetState(ctx context.Context, ruleID string) (*AlertState, error) {
	key := alertKeyPrefix + ruleID
	result, err := sm.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, fmt.Errorf("redis hgetall: %w", err)
	}
	if len(result) == 0 {
		return &AlertState{Status: domain.AlertStatusOK}, nil
	}

	state := &AlertState{}
	if v, ok := result["status"]; ok {
		state.Status = domain.AlertStatus(v)
	}
	if v, ok := result["fired_at"]; ok && v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err == nil {
			state.FiredAt = &t
		}
	}
	if v, ok := result["acked_at"]; ok && v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err == nil {
			state.AckedAt = &t
		}
	}
	return state, nil
}

// TransitionToFiring moves the alert from OK to FIRING state.
// It creates a new incident and persists the state in Redis.
func (sm *StateMachine) TransitionToFiring(ctx context.Context, rule *domain.AlertRule) error {
	state, err := sm.GetState(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("getting state: %w", err)
	}

	// Only allow OK -> FIRING.
	if state.Status != domain.AlertStatusOK {
		return fmt.Errorf("invalid transition: %s -> firing", state.Status)
	}

	now := time.Now().UTC()
	state.Status = domain.AlertStatusFiring
	state.FiredAt = &now

	if err := sm.saveState(ctx, rule.ID, state); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	// Determine severity from rule config or default to warning.
	severity := domain.IncidentSeverityWarning
	if s, ok := rule.Config["severity"].(string); ok {
		sev := domain.IncidentSeverity(s)
		if sev.IsValid() {
			severity = sev
		}
	}

	// Create incident.
	incident := &domain.Incident{
		ServiceID:   rule.ServiceID,
		AlertRuleID: rule.ID,
		Title:       fmt.Sprintf("Alert: %s", rule.Name),
		Status:      domain.IncidentStatusOpen,
		Severity:    severity,
		StartedAt:   now,
		Notes:       []domain.IncidentNote{},
	}

	if err := sm.incidentRepo.Create(ctx, incident); err != nil {
		sm.logger.Error("failed to create incident", "error", err, "rule_id", rule.ID)
		return fmt.Errorf("creating incident: %w", err)
	}

	sm.logger.Info("alert fired", "rule_id", rule.ID, "incident_id", incident.ID)
	return nil
}

// TransitionToAcknowledged moves the alert from FIRING to ACKNOWLEDGED state.
func (sm *StateMachine) TransitionToAcknowledged(ctx context.Context, ruleID string) error {
	state, err := sm.GetState(ctx, ruleID)
	if err != nil {
		return fmt.Errorf("getting state: %w", err)
	}

	if state.Status != domain.AlertStatusFiring {
		return fmt.Errorf("invalid transition: %s -> acknowledged", state.Status)
	}

	now := time.Now().UTC()
	state.Status = domain.AlertStatusAcknowledged
	state.AckedAt = &now

	if err := sm.saveState(ctx, ruleID, state); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	sm.logger.Info("alert acknowledged", "rule_id", ruleID)
	return nil
}

// TransitionToOK moves the alert from FIRING or ACKNOWLEDGED to OK state.
// It resolves any open incidents for the rule.
func (sm *StateMachine) TransitionToOK(ctx context.Context, rule *domain.AlertRule) error {
	state, err := sm.GetState(ctx, rule.ID)
	if err != nil {
		return fmt.Errorf("getting state: %w", err)
	}

	if state.Status != domain.AlertStatusFiring && state.Status != domain.AlertStatusAcknowledged {
		return fmt.Errorf("invalid transition: %s -> ok", state.Status)
	}

	state.Status = domain.AlertStatusOK
	state.FiredAt = nil
	state.AckedAt = nil

	if err := sm.saveState(ctx, rule.ID, state); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	// Resolve open incidents for this rule.
	incidents, err := sm.incidentRepo.ListByService(ctx, rule.ServiceID)
	if err != nil {
		sm.logger.Error("failed to list incidents for resolution", "error", err, "rule_id", rule.ID)
		return nil
	}

	now := time.Now().UTC()
	for _, inc := range incidents {
		if inc.AlertRuleID == rule.ID && inc.Status != domain.IncidentStatusResolved {
			inc.Status = domain.IncidentStatusResolved
			inc.ResolvedAt = &now
			if err := sm.incidentRepo.Update(ctx, inc); err != nil {
				sm.logger.Error("failed to resolve incident", "error", err, "incident_id", inc.ID)
			}
		}
	}

	sm.logger.Info("alert resolved", "rule_id", rule.ID)
	return nil
}

// saveState persists the alert state to Redis.
func (sm *StateMachine) saveState(ctx context.Context, ruleID string, state *AlertState) error {
	key := alertKeyPrefix + ruleID
	fields := map[string]any{
		"status": string(state.Status),
	}
	if state.FiredAt != nil {
		fields["fired_at"] = state.FiredAt.Format(time.RFC3339Nano)
	} else {
		fields["fired_at"] = ""
	}
	if state.AckedAt != nil {
		fields["acked_at"] = state.AckedAt.Format(time.RFC3339Nano)
	} else {
		fields["acked_at"] = ""
	}

	if err := sm.rdb.HSet(ctx, key, fields).Err(); err != nil {
		return fmt.Errorf("redis hset: %w", err)
	}
	return nil
}
