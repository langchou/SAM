package alert

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/testutil"
)

func setupStateMachine(t *testing.T) (*StateMachine, *testutil.MockIncidentRepository, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })

	incidentRepo := testutil.NewMockIncidentRepository()
	sm := NewStateMachine(rdb, incidentRepo, testLogger())
	return sm, incidentRepo, mr
}

func TestStateMachine_InitialStateIsOK(t *testing.T) {
	sm, _, _ := setupStateMachine(t)
	ctx := context.Background()

	state, err := sm.GetState(ctx, "nonexistent-rule")
	require.NoError(t, err)
	assert.Equal(t, domain.AlertStatusOK, state.Status)
	assert.Nil(t, state.FiredAt)
	assert.Nil(t, state.AckedAt)
}

func TestStateMachine_TransitionOKToFiring(t *testing.T) {
	sm, incidentRepo, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-1",
		ServiceID: "svc-1",
		Name:      "Test Alert",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}

	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	// Verify state in Redis.
	state, err := sm.GetState(ctx, "rule-1")
	require.NoError(t, err)
	assert.Equal(t, domain.AlertStatusFiring, state.Status)
	assert.NotNil(t, state.FiredAt)

	// Verify incident was created.
	incidents, err := incidentRepo.ListByService(ctx, "svc-1")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusOpen, incidents[0].Status)
	assert.Equal(t, "rule-1", incidents[0].AlertRuleID)
	assert.Equal(t, domain.IncidentSeverityWarning, incidents[0].Severity)
}

func TestStateMachine_TransitionFiringToAcknowledged(t *testing.T) {
	sm, _, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-2",
		ServiceID: "svc-1",
		Name:      "Test Alert",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
	}

	// First transition to FIRING.
	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	// Then acknowledge.
	err = sm.TransitionToAcknowledged(ctx, "rule-2")
	require.NoError(t, err)

	state, err := sm.GetState(ctx, "rule-2")
	require.NoError(t, err)
	assert.Equal(t, domain.AlertStatusAcknowledged, state.Status)
	assert.NotNil(t, state.AckedAt)
}

func TestStateMachine_TransitionFiringToOK(t *testing.T) {
	sm, incidentRepo, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-3",
		ServiceID: "svc-2",
		Name:      "Resolve Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
	}

	// Fire alert.
	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	// Resolve.
	err = sm.TransitionToOK(ctx, rule)
	require.NoError(t, err)

	state, err := sm.GetState(ctx, "rule-3")
	require.NoError(t, err)
	assert.Equal(t, domain.AlertStatusOK, state.Status)
	assert.Nil(t, state.FiredAt)

	// Verify incident was resolved.
	incidents, err := incidentRepo.ListByService(ctx, "svc-2")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusResolved, incidents[0].Status)
	assert.NotNil(t, incidents[0].ResolvedAt)
}

func TestStateMachine_TransitionAcknowledgedToOK(t *testing.T) {
	sm, _, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-4",
		ServiceID: "svc-3",
		Name:      "Ack Resolve Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
	}

	// Fire and acknowledge.
	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)
	err = sm.TransitionToAcknowledged(ctx, "rule-4")
	require.NoError(t, err)

	// Resolve from acknowledged.
	err = sm.TransitionToOK(ctx, rule)
	require.NoError(t, err)

	state, err := sm.GetState(ctx, "rule-4")
	require.NoError(t, err)
	assert.Equal(t, domain.AlertStatusOK, state.Status)
}

func TestStateMachine_InvalidTransitions(t *testing.T) {
	sm, _, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-5",
		ServiceID: "svc-4",
		Name:      "Invalid Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
	}

	// Cannot ack from OK.
	err := sm.TransitionToAcknowledged(ctx, "rule-5")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid transition")

	// Cannot resolve from OK.
	err = sm.TransitionToOK(ctx, rule)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid transition")

	// Fire, then try to fire again.
	err = sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	err = sm.TransitionToFiring(ctx, rule)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid transition")
}

func TestStateMachine_SeverityFromConfig(t *testing.T) {
	sm, incidentRepo, _ := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-sev",
		ServiceID: "svc-sev",
		Name:      "Severity Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3, "severity": "critical"},
	}

	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	incidents, err := incidentRepo.ListByService(ctx, "svc-sev")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentSeverityCritical, incidents[0].Severity)
}

func TestStateMachine_PersistsStateInRedis(t *testing.T) {
	sm, _, mr := setupStateMachine(t)
	ctx := context.Background()

	rule := &domain.AlertRule{
		ID:        "rule-persist",
		ServiceID: "svc-persist",
		Name:      "Persist Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
	}

	err := sm.TransitionToFiring(ctx, rule)
	require.NoError(t, err)

	// Verify data is in Redis.
	key := alertKeyPrefix + "rule-persist"
	statusVal := mr.HGet(key, "status")
	assert.Equal(t, "firing", statusVal)

	firedAt := mr.HGet(key, "fired_at")
	assert.NotEmpty(t, firedAt)

	// Parse and verify it's a valid time.
	_, err = time.Parse(time.RFC3339Nano, firedAt)
	require.NoError(t, err)
}
