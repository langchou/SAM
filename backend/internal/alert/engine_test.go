package alert

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
	"github.com/jonty/sam/internal/testutil"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func setupTestEngine(t *testing.T) (*Engine, *event.Bus, *testutil.MockIncidentRepository) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })

	incidentRepo := testutil.NewMockIncidentRepository()
	logger := testLogger()
	sm := NewStateMachine(rdb, incidentRepo, logger)
	nr := NewNotifierRegistry(logger)
	bus := event.NewBus(64)
	t.Cleanup(func() { bus.Close() })

	cfg := config.AlertConfig{
		EvaluationInterval: 10 * time.Second,
		DefaultCooldown:    1 * time.Second,
	}

	engine := NewEngine(cfg, sm, nr, bus, logger)
	return engine, bus, incidentRepo
}

func TestEngine_AddRemoveRule(t *testing.T) {
	engine, _, _ := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-1",
		ServiceID: "svc-1",
		Name:      "Test Rule",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}

	engine.AddRule(rule)

	engine.mu.RLock()
	_, exists := engine.rules["rule-1"]
	engine.mu.RUnlock()
	assert.True(t, exists)

	engine.RemoveRule("rule-1")

	engine.mu.RLock()
	_, exists = engine.rules["rule-1"]
	engine.mu.RUnlock()
	assert.False(t, exists)
}

func TestEngine_UpdateRule(t *testing.T) {
	engine, _, _ := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-1",
		ServiceID: "svc-1",
		Name:      "Test Rule",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}
	engine.AddRule(rule)

	updated := &domain.AlertRule{
		ID:        "rule-1",
		ServiceID: "svc-1",
		Name:      "Updated Rule",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 5},
		IsEnabled: true,
	}
	engine.UpdateRule(updated)

	engine.mu.RLock()
	r := engine.rules["rule-1"]
	engine.mu.RUnlock()
	assert.Equal(t, "Updated Rule", r.Name)
	assert.Equal(t, 5, getConfigInt(r.Config, "threshold", 0))
}

func TestEngine_ConsecutiveFailureRule(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-cf",
		ServiceID: "svc-1",
		Name:      "Consecutive Failure",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
		Cooldown:  1 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Send 3 consecutive failures.
	for i := 0; i < 3; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-1",
				Success:   false,
				ErrorMsg:  "connection refused",
			},
		})
		time.Sleep(30 * time.Millisecond)
	}

	time.Sleep(100 * time.Millisecond)

	// Verify an incident was created.
	incidents, err := incidentRepo.ListByService(context.Background(), "svc-1")
	require.NoError(t, err)
	assert.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusOpen, incidents[0].Status)
}

func TestEngine_LatencyThresholdRule(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-lt",
		ServiceID: "svc-2",
		Name:      "Latency Threshold",
		RuleType:  domain.AlertRuleLatencyThreshold,
		Config:    map[string]any{"threshold_ms": 100.0, "count": 2},
		IsEnabled: true,
		Cooldown:  1 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Send 2 probes with high latency.
	for i := 0; i < 2; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-2",
				Success:   true,
				LatencyMs: 200.0,
			},
		})
		time.Sleep(30 * time.Millisecond)
	}

	time.Sleep(100 * time.Millisecond)

	incidents, err := incidentRepo.ListByService(context.Background(), "svc-2")
	require.NoError(t, err)
	assert.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusOpen, incidents[0].Status)
}

func TestEngine_ConsecutiveFailureResolves(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-resolve",
		ServiceID: "svc-3",
		Name:      "Resolve Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 2},
		IsEnabled: true,
		Cooldown:  1 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Trigger alert with 2 failures.
	for i := 0; i < 2; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-3",
				Success:   false,
			},
		})
		time.Sleep(30 * time.Millisecond)
	}

	time.Sleep(100 * time.Millisecond)

	// Verify alert fired.
	incidents, err := incidentRepo.ListByService(context.Background(), "svc-3")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusOpen, incidents[0].Status)

	// Send a success to resolve.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-3",
			Success:   true,
		},
	})

	time.Sleep(100 * time.Millisecond)

	// Verify incident is resolved.
	incidents, err = incidentRepo.ListByService(context.Background(), "svc-3")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusResolved, incidents[0].Status)
}

func TestEngine_CooldownPreventsReFire(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-cd",
		ServiceID: "svc-cd",
		Name:      "Cooldown Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 1},
		IsEnabled: true,
		Cooldown:  5 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// First failure triggers alert.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-cd",
			Success:   false,
		},
	})
	time.Sleep(100 * time.Millisecond)

	// Second failure should not create another incident (cooldown).
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-cd",
			Success:   false,
		},
	})
	time.Sleep(100 * time.Millisecond)

	incidents, err := incidentRepo.ListByService(context.Background(), "svc-cd")
	require.NoError(t, err)
	// Only one incident should exist due to cooldown.
	assert.Len(t, incidents, 1)
}

func TestEngine_DisabledRuleSkipped(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-disabled",
		ServiceID: "svc-dis",
		Name:      "Disabled Rule",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 1},
		IsEnabled: false,
		Cooldown:  1 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-dis",
			Success:   false,
		},
	})
	time.Sleep(100 * time.Millisecond)

	incidents, err := incidentRepo.ListByService(context.Background(), "svc-dis")
	require.NoError(t, err)
	assert.Len(t, incidents, 0)
}

func TestEngine_ServiceUpResolvesAlerts(t *testing.T) {
	engine, bus, incidentRepo := setupTestEngine(t)

	rule := &domain.AlertRule{
		ID:        "rule-up",
		ServiceID: "svc-up",
		Name:      "Service Up Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 1},
		IsEnabled: true,
		Cooldown:  1 * time.Second,
	}
	engine.AddRule(rule)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Trigger alert.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-up",
			Success:   false,
		},
	})
	time.Sleep(100 * time.Millisecond)

	// Simulate service up event.
	bus.Publish(event.Event{
		Type:      event.EventServiceUp,
		Timestamp: time.Now(),
		Data: map[string]string{
			"service_id": "svc-up",
			"from":       "down",
			"to":         "up",
		},
	})
	time.Sleep(100 * time.Millisecond)

	incidents, err := incidentRepo.ListByService(context.Background(), "svc-up")
	require.NoError(t, err)
	require.Len(t, incidents, 1)
	assert.Equal(t, domain.IncidentStatusResolved, incidents[0].Status)
}

func TestGetConfigInt(t *testing.T) {
	tests := []struct {
		name     string
		cfg      map[string]any
		key      string
		def      int
		expected int
	}{
		{"int value", map[string]any{"k": 5}, "k", 0, 5},
		{"float64 value", map[string]any{"k": 5.0}, "k", 0, 5},
		{"int64 value", map[string]any{"k": int64(5)}, "k", 0, 5},
		{"missing key", map[string]any{}, "k", 3, 3},
		{"wrong type", map[string]any{"k": "not_int"}, "k", 7, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getConfigInt(tt.cfg, tt.key, tt.def)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetConfigFloat(t *testing.T) {
	tests := []struct {
		name     string
		cfg      map[string]any
		key      string
		def      float64
		expected float64
	}{
		{"float64 value", map[string]any{"k": 5.5}, "k", 0, 5.5},
		{"int value", map[string]any{"k": 5}, "k", 0, 5.0},
		{"int64 value", map[string]any{"k": int64(5)}, "k", 0, 5.0},
		{"missing key", map[string]any{}, "k", 3.3, 3.3},
		{"wrong type", map[string]any{"k": "not_float"}, "k", 7.7, 7.7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getConfigFloat(tt.cfg, tt.key, tt.def)
			assert.Equal(t, tt.expected, result)
		})
	}
}
