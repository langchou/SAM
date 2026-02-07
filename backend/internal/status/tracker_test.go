package status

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

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func setupMiniredis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	return mr, rdb
}

func TestTracker_ProcessSuccessfulProbe(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(64)
	defer bus.Close()

	tracker := NewTracker(rdb, bus, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tracker.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Publish a successful probe result.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-1",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
			LatencyMs: 42.5,
		},
	})

	time.Sleep(100 * time.Millisecond)

	// Check status in Redis.
	ss, err := tracker.GetStatus(ctx, "svc-1")
	require.NoError(t, err)
	require.NotNil(t, ss)
	assert.Equal(t, domain.ServiceStatusUp, ss.Status)
	assert.Equal(t, 42.5, ss.LatencyMs)
	assert.Equal(t, 0, ss.ConsecutiveFailures)
}

func TestTracker_ConsecutiveFailuresTransition(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(64)
	defer bus.Close()

	// Subscribe to service down events.
	downCh := bus.Subscribe(event.EventServiceDown)

	tracker := NewTracker(rdb, bus, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tracker.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Send consecutive failures.
	for i := 0; i < consecutiveFailureThreshold; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-fail",
				ProbeType: domain.ProbeTypeHTTP,
				Success:   false,
				ErrorMsg:  "connection refused",
			},
		})
		time.Sleep(20 * time.Millisecond)
	}

	// Should receive a service down event.
	select {
	case evt := <-downCh:
		data, ok := evt.Data.(map[string]string)
		require.True(t, ok)
		assert.Equal(t, "svc-fail", data["service_id"])
		assert.Equal(t, "down", data["to"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for service down event")
	}

	// Check Redis state.
	ss, err := tracker.GetStatus(ctx, "svc-fail")
	require.NoError(t, err)
	require.NotNil(t, ss)
	assert.Equal(t, domain.ServiceStatusDown, ss.Status)
	assert.Equal(t, consecutiveFailureThreshold, ss.ConsecutiveFailures)
}

func TestTracker_RecoveryTransition(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(64)
	defer bus.Close()

	upCh := bus.Subscribe(event.EventServiceUp)

	tracker := NewTracker(rdb, bus, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tracker.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// First drive the service to down state.
	for i := 0; i < consecutiveFailureThreshold; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-recover",
				ProbeType: domain.ProbeTypeHTTP,
				Success:   false,
			},
		})
		time.Sleep(20 * time.Millisecond)
	}

	time.Sleep(50 * time.Millisecond)

	// Now send a successful probe to recover.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-recover",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
			LatencyMs: 10,
		},
	})

	// Should receive a service up event.
	select {
	case evt := <-upCh:
		data, ok := evt.Data.(map[string]string)
		require.True(t, ok)
		assert.Equal(t, "svc-recover", data["service_id"])
		assert.Equal(t, "up", data["to"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for service up event")
	}
}

func TestTracker_GetAllStatuses(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(64)
	defer bus.Close()

	tracker := NewTracker(rdb, bus, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tracker.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Publish results for two services.
	for _, svcID := range []string{"svc-a", "svc-b"} {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: svcID,
				ProbeType: domain.ProbeTypeHTTP,
				Success:   true,
				LatencyMs: 25,
			},
		})
	}

	time.Sleep(100 * time.Millisecond)

	statuses, err := tracker.GetAllStatuses(ctx)
	require.NoError(t, err)
	assert.Len(t, statuses, 2)
	assert.Equal(t, domain.ServiceStatusUp, statuses["svc-a"].Status)
	assert.Equal(t, domain.ServiceStatusUp, statuses["svc-b"].Status)
}

func TestTracker_GetStatusNotFound(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(16)
	defer bus.Close()

	tracker := NewTracker(rdb, bus, testLogger())

	ss, err := tracker.GetStatus(context.Background(), "nonexistent")
	require.NoError(t, err)
	assert.Nil(t, ss)
}

func TestTracker_FailureResetOnSuccess(t *testing.T) {
	mr, rdb := setupMiniredis(t)
	defer mr.Close()
	defer rdb.Close()

	bus := event.NewBus(64)
	defer bus.Close()

	tracker := NewTracker(rdb, bus, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go tracker.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	// Send some failures (but fewer than the threshold).
	for i := 0; i < consecutiveFailureThreshold-1; i++ {
		bus.Publish(event.Event{
			Type:      event.EventProbeCompleted,
			Timestamp: time.Now(),
			Data: domain.ProbeResult{
				Time:      time.Now(),
				ServiceID: "svc-reset",
				ProbeType: domain.ProbeTypeHTTP,
				Success:   false,
			},
		})
		time.Sleep(20 * time.Millisecond)
	}

	// Send a success to reset the counter.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-reset",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
		},
	})
	time.Sleep(50 * time.Millisecond)

	ss, err := tracker.GetStatus(ctx, "svc-reset")
	require.NoError(t, err)
	require.NotNil(t, ss)
	assert.Equal(t, domain.ServiceStatusUp, ss.Status)
	assert.Equal(t, 0, ss.ConsecutiveFailures)
}
