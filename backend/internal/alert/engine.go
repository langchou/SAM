package alert

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// ruleState tracks per-rule evaluation state in memory.
type ruleState struct {
	consecutiveFailures int
	latencyBreaches     int
	lastFiredAt         time.Time
}

// Engine evaluates alert rules against incoming probe results and manages
// alert state transitions and notifications.
type Engine struct {
	mu           sync.RWMutex
	rules        map[string]*domain.AlertRule
	ruleStates   map[string]*ruleState
	stateMachine *StateMachine
	notifier     *NotifierRegistry
	eventBus     *event.Bus
	cfg          config.AlertConfig
	logger       *slog.Logger
}

// NewEngine creates a new alert engine.
func NewEngine(
	cfg config.AlertConfig,
	stateMachine *StateMachine,
	notifier *NotifierRegistry,
	eventBus *event.Bus,
	logger *slog.Logger,
) *Engine {
	return &Engine{
		rules:        make(map[string]*domain.AlertRule),
		ruleStates:   make(map[string]*ruleState),
		stateMachine: stateMachine,
		notifier:     notifier,
		eventBus:     eventBus,
		cfg:          cfg,
		logger:       logger,
	}
}

// AddRule registers an alert rule for evaluation.
func (e *Engine) AddRule(rule *domain.AlertRule) {
	e.mu.Lock()
	defer e.mu.Unlock()

	copied := *rule
	e.rules[rule.ID] = &copied
	if _, exists := e.ruleStates[rule.ID]; !exists {
		e.ruleStates[rule.ID] = &ruleState{}
	}
}

// RemoveRule unregisters an alert rule.
func (e *Engine) RemoveRule(ruleID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	delete(e.rules, ruleID)
	delete(e.ruleStates, ruleID)
}

// UpdateRule replaces an existing alert rule.
func (e *Engine) UpdateRule(rule *domain.AlertRule) {
	e.mu.Lock()
	defer e.mu.Unlock()

	copied := *rule
	e.rules[rule.ID] = &copied
	// Preserve existing rule state on update.
}

// Run starts the alert engine. It subscribes to probe events and evaluates
// rules until the context is cancelled.
func (e *Engine) Run(ctx context.Context) error {
	probeCh := e.eventBus.Subscribe(event.EventProbeCompleted)
	downCh := e.eventBus.Subscribe(event.EventServiceDown)
	upCh := e.eventBus.Subscribe(event.EventServiceUp)

	e.logger.Info("alert engine started")

	for {
		select {
		case <-ctx.Done():
			e.logger.Info("alert engine stopping")
			return nil

		case evt, ok := <-probeCh:
			if !ok {
				return nil
			}
			result, ok := evt.Data.(domain.ProbeResult)
			if !ok {
				e.logger.Warn("unexpected event data type in alert engine")
				continue
			}
			e.handleProbeResult(ctx, result)

		case evt, ok := <-downCh:
			if !ok {
				return nil
			}
			data, ok := evt.Data.(map[string]string)
			if !ok {
				continue
			}
			e.logger.Info("service down event received", "service_id", data["service_id"])

		case evt, ok := <-upCh:
			if !ok {
				return nil
			}
			data, ok := evt.Data.(map[string]string)
			if !ok {
				continue
			}
			serviceID := data["service_id"]
			e.handleServiceUp(ctx, serviceID)
		}
	}
}

// handleProbeResult evaluates all rules for the service against the probe result.
func (e *Engine) handleProbeResult(ctx context.Context, result domain.ProbeResult) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, rule := range e.rules {
		if rule.ServiceID != result.ServiceID || !rule.IsEnabled {
			continue
		}

		state := e.ruleStates[rule.ID]
		if state == nil {
			state = &ruleState{}
			e.ruleStates[rule.ID] = state
		}

		shouldFire := e.evaluateRule(rule, state, result)
		if shouldFire {
			e.fireAlert(ctx, rule, state, result)
		} else if result.Success {
			e.resolveIfFiring(ctx, rule, state)
		}
	}
}

// handleServiceUp resolves all firing alerts for the given service.
func (e *Engine) handleServiceUp(ctx context.Context, serviceID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, rule := range e.rules {
		if rule.ServiceID != serviceID || !rule.IsEnabled {
			continue
		}
		state := e.ruleStates[rule.ID]
		if state == nil {
			continue
		}
		e.resolveIfFiring(ctx, rule, state)
	}
}

// evaluateRule checks if a rule condition is met based on the probe result.
func (e *Engine) evaluateRule(rule *domain.AlertRule, state *ruleState, result domain.ProbeResult) bool {
	switch rule.RuleType {
	case domain.AlertRuleConsecutiveFailure:
		return e.evalConsecutiveFailure(rule, state, result)
	case domain.AlertRuleLatencyThreshold:
		return e.evalLatencyThreshold(rule, state, result)
	case domain.AlertRuleSLABreach:
		// SLA breach is evaluated differently - not per-probe.
		return false
	default:
		return false
	}
}

// evalConsecutiveFailure evaluates the consecutive_failure rule type.
func (e *Engine) evalConsecutiveFailure(rule *domain.AlertRule, state *ruleState, result domain.ProbeResult) bool {
	threshold := getConfigInt(rule.Config, "threshold", 3)

	if !result.Success {
		state.consecutiveFailures++
	} else {
		state.consecutiveFailures = 0
	}

	return state.consecutiveFailures >= threshold
}

// evalLatencyThreshold evaluates the latency_threshold rule type.
func (e *Engine) evalLatencyThreshold(rule *domain.AlertRule, state *ruleState, result domain.ProbeResult) bool {
	thresholdMs := getConfigFloat(rule.Config, "threshold_ms", 1000.0)
	count := getConfigInt(rule.Config, "count", 3)

	if result.LatencyMs > thresholdMs {
		state.latencyBreaches++
	} else {
		state.latencyBreaches = 0
	}

	return state.latencyBreaches >= count
}

// fireAlert fires the alert if cooldown has elapsed.
func (e *Engine) fireAlert(ctx context.Context, rule *domain.AlertRule, state *ruleState, result domain.ProbeResult) {
	cooldown := rule.Cooldown
	if cooldown == 0 {
		cooldown = e.cfg.DefaultCooldown
	}

	if !state.lastFiredAt.IsZero() && time.Since(state.lastFiredAt) < cooldown {
		return
	}

	if err := e.stateMachine.TransitionToFiring(ctx, rule); err != nil {
		e.logger.Debug("cannot transition to firing", "rule_id", rule.ID, "error", err)
		return
	}

	state.lastFiredAt = time.Now()

	notification := Notification{
		ServiceID: rule.ServiceID,
		RuleName:  rule.Name,
		Status:    "firing",
		Message:   fmt.Sprintf("Alert %s triggered for service %s (latency: %.2fms, success: %v)", rule.Name, result.ServiceID, result.LatencyMs, result.Success),
		Timestamp: time.Now(),
	}

	e.notifier.Notify(ctx, rule, notification)
}

// resolveIfFiring resolves the alert if it's currently firing.
func (e *Engine) resolveIfFiring(ctx context.Context, rule *domain.AlertRule, state *ruleState) {
	alertState, err := e.stateMachine.GetState(ctx, rule.ID)
	if err != nil {
		e.logger.Error("failed to get alert state", "error", err, "rule_id", rule.ID)
		return
	}

	if alertState.Status == domain.AlertStatusFiring || alertState.Status == domain.AlertStatusAcknowledged {
		if err := e.stateMachine.TransitionToOK(ctx, rule); err != nil {
			e.logger.Error("failed to resolve alert", "error", err, "rule_id", rule.ID)
			return
		}

		// Reset state.
		state.consecutiveFailures = 0
		state.latencyBreaches = 0

		notification := Notification{
			ServiceID: rule.ServiceID,
			RuleName:  rule.Name,
			Status:    "resolved",
			Message:   fmt.Sprintf("Alert %s resolved for service %s", rule.Name, rule.ServiceID),
			Timestamp: time.Now(),
		}

		e.notifier.Notify(ctx, rule, notification)
	}
}

// getConfigInt extracts an integer from a config map with a default value.
func getConfigInt(cfg map[string]any, key string, defaultVal int) int {
	v, ok := cfg[key]
	if !ok {
		return defaultVal
	}
	switch val := v.(type) {
	case int:
		return val
	case float64:
		return int(val)
	case int64:
		return int(val)
	default:
		return defaultVal
	}
}

// getConfigFloat extracts a float64 from a config map with a default value.
func getConfigFloat(cfg map[string]any, key string, defaultVal float64) float64 {
	v, ok := cfg[key]
	if !ok {
		return defaultVal
	}
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	default:
		return defaultVal
	}
}
