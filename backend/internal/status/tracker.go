// Package status provides the service status tracker that maintains
// real-time service state in Redis based on probe results.
package status

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

const (
	// statusKeyPrefix is the Redis key prefix for service status hashes.
	statusKeyPrefix = "sam:status:"

	// consecutiveFailureThreshold is the number of consecutive failures
	// before a service is considered down.
	consecutiveFailureThreshold = 3
)

// ServiceStatus represents the current status of a service as stored in Redis.
type ServiceStatus struct {
	Status              domain.ServiceStatus `json:"status"`
	LastCheck           time.Time            `json:"last_check"`
	LatencyMs           float64              `json:"latency_ms"`
	ConsecutiveFailures int                  `json:"consecutive_failures"`
}

// Tracker maintains per-service status in Redis by listening to probe events.
type Tracker struct {
	rdb      redis.Cmdable
	eventBus *event.Bus
	logger   *slog.Logger

	// In-memory state for tracking consecutive failures.
	mu    sync.RWMutex
	state map[string]*ServiceStatus
}

// NewTracker creates a new status tracker.
func NewTracker(rdb redis.Cmdable, eventBus *event.Bus, logger *slog.Logger) *Tracker {
	return &Tracker{
		rdb:      rdb,
		eventBus: eventBus,
		logger:   logger,
		state:    make(map[string]*ServiceStatus),
	}
}

// Run starts the tracker. It subscribes to probe completed events
// and processes them until the context is cancelled.
func (t *Tracker) Run(ctx context.Context) error {
	ch := t.eventBus.Subscribe(event.EventProbeCompleted)

	t.logger.Info("status tracker started")

	for {
		select {
		case <-ctx.Done():
			t.logger.Info("status tracker stopping")
			return nil
		case evt, ok := <-ch:
			if !ok {
				return nil
			}
			result, ok := evt.Data.(domain.ProbeResult)
			if !ok {
				t.logger.Warn("unexpected event data type in status tracker")
				continue
			}
			t.processResult(ctx, result)
		}
	}
}

// processResult updates the service status based on a probe result.
func (t *Tracker) processResult(ctx context.Context, result domain.ProbeResult) {
	t.mu.Lock()

	ss, exists := t.state[result.ServiceID]
	if !exists {
		ss = &ServiceStatus{
			Status: domain.ServiceStatusUnknown,
		}
		t.state[result.ServiceID] = ss
	}

	prevStatus := ss.Status
	ss.LastCheck = result.Time
	ss.LatencyMs = result.LatencyMs

	if result.Success {
		ss.ConsecutiveFailures = 0
		ss.Status = domain.ServiceStatusUp
	} else {
		ss.ConsecutiveFailures++
		if ss.ConsecutiveFailures >= consecutiveFailureThreshold {
			ss.Status = domain.ServiceStatusDown
		}
	}

	newStatus := ss.Status
	// Copy for Redis update.
	statusCopy := *ss
	t.mu.Unlock()

	// Update Redis.
	if err := t.updateRedis(ctx, result.ServiceID, &statusCopy); err != nil {
		t.logger.Error("failed to update status in Redis",
			"error", err,
			"service_id", result.ServiceID,
		)
	}

	// Publish state transition events.
	if prevStatus != newStatus {
		t.publishTransition(result.ServiceID, prevStatus, newStatus)
	}
}

// updateRedis writes the service status to a Redis hash.
func (t *Tracker) updateRedis(ctx context.Context, serviceID string, ss *ServiceStatus) error {
	key := statusKeyPrefix + serviceID
	fields := map[string]any{
		"status":               string(ss.Status),
		"last_check":           ss.LastCheck.Format(time.RFC3339Nano),
		"latency_ms":           fmt.Sprintf("%.2f", ss.LatencyMs),
		"consecutive_failures": strconv.Itoa(ss.ConsecutiveFailures),
	}

	if err := t.rdb.HSet(ctx, key, fields).Err(); err != nil {
		return fmt.Errorf("redis hset: %w", err)
	}
	return nil
}

// publishTransition publishes service up/down events on the event bus.
func (t *Tracker) publishTransition(serviceID string, from, to domain.ServiceStatus) {
	t.logger.Info("service status changed",
		"service_id", serviceID,
		"from", string(from),
		"to", string(to),
	)

	data := map[string]string{
		"service_id": serviceID,
		"from":       string(from),
		"to":         string(to),
	}

	switch to {
	case domain.ServiceStatusDown:
		t.eventBus.Publish(event.Event{
			Type:      event.EventServiceDown,
			Timestamp: time.Now(),
			Data:      data,
		})
	case domain.ServiceStatusUp:
		t.eventBus.Publish(event.Event{
			Type:      event.EventServiceUp,
			Timestamp: time.Now(),
			Data:      data,
		})
	}
}

// GetStatus retrieves the current status of a service from Redis.
func (t *Tracker) GetStatus(ctx context.Context, serviceID string) (*ServiceStatus, error) {
	key := statusKeyPrefix + serviceID
	result, err := t.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, fmt.Errorf("redis hgetall: %w", err)
	}
	if len(result) == 0 {
		return nil, nil
	}

	return parseServiceStatus(result)
}

// GetAllStatuses retrieves the status of all tracked services from in-memory state.
func (t *Tracker) GetAllStatuses(_ context.Context) (map[string]*ServiceStatus, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	statuses := make(map[string]*ServiceStatus, len(t.state))
	for id, ss := range t.state {
		copy := *ss
		statuses[id] = &copy
	}
	return statuses, nil
}

// parseServiceStatus parses a Redis hash result into a ServiceStatus.
func parseServiceStatus(fields map[string]string) (*ServiceStatus, error) {
	ss := &ServiceStatus{}

	if v, ok := fields["status"]; ok {
		ss.Status = domain.ServiceStatus(v)
	}
	if v, ok := fields["last_check"]; ok {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err == nil {
			ss.LastCheck = t
		}
	}
	if v, ok := fields["latency_ms"]; ok {
		f, err := strconv.ParseFloat(v, 64)
		if err == nil {
			ss.LatencyMs = f
		}
	}
	if v, ok := fields["consecutive_failures"]; ok {
		n, err := strconv.Atoi(v)
		if err == nil {
			ss.ConsecutiveFailures = n
		}
	}

	return ss, nil
}
