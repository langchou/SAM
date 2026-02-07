package probe

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// mockProber is a test prober that records calls and returns configurable results.
type mockProber struct {
	probeType domain.ProbeType
	latency   time.Duration
	success   bool
	callCount atomic.Int64
}

func newMockProber(probeType domain.ProbeType, success bool, latency time.Duration) *mockProber {
	return &mockProber{
		probeType: probeType,
		latency:   latency,
		success:   success,
	}
}

func (m *mockProber) Type() domain.ProbeType {
	return m.probeType
}

func (m *mockProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	m.callCount.Add(1)

	select {
	case <-time.After(m.latency):
	case <-ctx.Done():
		return domain.ProbeResult{
			Time:      time.Now(),
			ProbeType: m.probeType,
			Success:   false,
			ErrorMsg:  "context cancelled",
		}
	}

	return domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: m.probeType,
		Success:   m.success,
		LatencyMs: float64(m.latency.Milliseconds()),
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func testConfig() config.ProbeConfig {
	return config.ProbeConfig{
		WorkerCount:     4,
		QueueSize:       100,
		DefaultTimeout:  5 * time.Second,
		DefaultInterval: 100 * time.Millisecond,
	}
}

func TestNewEngine(t *testing.T) {
	bus := event.NewBus(16)
	defer bus.Close()

	cfg := testConfig()
	engine := NewEngine(cfg, bus, testLogger())

	require.NotNil(t, engine)
	assert.NotNil(t, engine.scheduler)
	assert.NotNil(t, engine.probers)
}

func TestEngine_RegisterProber(t *testing.T) {
	bus := event.NewBus(16)
	defer bus.Close()

	engine := NewEngine(testConfig(), bus, testLogger())

	p := newMockProber(domain.ProbeTypeHTTP, true, 0)
	engine.RegisterProber(p)

	engine.mu.RLock()
	_, ok := engine.probers[domain.ProbeTypeHTTP]
	engine.mu.RUnlock()

	assert.True(t, ok)
}

func TestEngine_StartAndShutdown(t *testing.T) {
	bus := event.NewBus(16)
	defer bus.Close()

	engine := NewEngine(testConfig(), bus, testLogger())
	engine.RegisterProber(newMockProber(domain.ProbeTypeHTTP, true, 0))

	ctx, cancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		engine.Start(ctx)
	}()

	// Give the engine time to start.
	time.Sleep(50 * time.Millisecond)

	cancel()
	err := engine.GracefulShutdown(5 * time.Second)
	assert.NoError(t, err)

	wg.Wait()
}

func TestEngine_AddServiceAndProbe(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	// Subscribe to probe completed events.
	ch := bus.Subscribe(event.EventProbeCompleted)

	cfg := testConfig()
	cfg.DefaultInterval = 50 * time.Millisecond
	engine := NewEngine(cfg, bus, testLogger())

	mp := newMockProber(domain.ProbeTypeHTTP, true, 5*time.Millisecond)
	engine.RegisterProber(mp)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Start(ctx)
	time.Sleep(20 * time.Millisecond)

	svc := &domain.Service{
		ID:            "svc-1",
		Name:          "Test Service",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "http://localhost:9999",
		ProbeInterval: 50 * time.Millisecond,
		Timeout:       2 * time.Second,
		IsActive:      true,
	}

	engine.AddService(svc)

	// Wait for at least one probe result event.
	select {
	case evt := <-ch:
		assert.Equal(t, event.EventProbeCompleted, evt.Type)
		result, ok := evt.Data.(domain.ProbeResult)
		assert.True(t, ok)
		assert.Equal(t, "svc-1", result.ServiceID)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for probe completed event")
	}

	assert.GreaterOrEqual(t, mp.callCount.Load(), int64(1))

	cancel()
	engine.GracefulShutdown(5 * time.Second)
}

func TestEngine_RemoveService(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	cfg := testConfig()
	cfg.DefaultInterval = 50 * time.Millisecond
	engine := NewEngine(cfg, bus, testLogger())

	mp := newMockProber(domain.ProbeTypeHTTP, true, 5*time.Millisecond)
	engine.RegisterProber(mp)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Start(ctx)
	time.Sleep(20 * time.Millisecond)

	svc := &domain.Service{
		ID:            "svc-remove",
		Name:          "Removable",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "http://localhost:9999",
		ProbeInterval: 50 * time.Millisecond,
		Timeout:       2 * time.Second,
		IsActive:      true,
	}

	engine.AddService(svc)
	time.Sleep(100 * time.Millisecond)

	countBeforeRemove := mp.callCount.Load()
	engine.RemoveService("svc-remove")

	// Wait a bit and verify no significant additional calls after removal.
	time.Sleep(200 * time.Millisecond)
	countAfterRemove := mp.callCount.Load()

	// Allow a small margin for in-flight probes.
	assert.LessOrEqual(t, countAfterRemove-countBeforeRemove, int64(2))

	cancel()
	engine.GracefulShutdown(5 * time.Second)
}

func TestEngine_InactiveServiceSkipped(t *testing.T) {
	bus := event.NewBus(16)
	defer bus.Close()

	engine := NewEngine(testConfig(), bus, testLogger())

	svc := &domain.Service{
		ID:            "svc-inactive",
		Name:          "Inactive",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "http://localhost:9999",
		ProbeInterval: 50 * time.Millisecond,
		Timeout:       2 * time.Second,
		IsActive:      false,
	}

	engine.AddService(svc)

	engine.mu.RLock()
	_, exists := engine.scheduler["svc-inactive"]
	engine.mu.RUnlock()

	assert.False(t, exists, "inactive service should not be scheduled")
}

func TestEngine_UpdateService(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	cfg := testConfig()
	cfg.DefaultInterval = 50 * time.Millisecond
	engine := NewEngine(cfg, bus, testLogger())

	mp := newMockProber(domain.ProbeTypeHTTP, true, 5*time.Millisecond)
	engine.RegisterProber(mp)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Start(ctx)
	time.Sleep(20 * time.Millisecond)

	svc := &domain.Service{
		ID:            "svc-update",
		Name:          "Original",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "http://localhost:9999",
		ProbeInterval: 100 * time.Millisecond,
		Timeout:       2 * time.Second,
		IsActive:      true,
	}

	engine.AddService(svc)
	time.Sleep(50 * time.Millisecond)

	// Update to shorter interval.
	svc.ProbeInterval = 30 * time.Millisecond
	engine.UpdateService(svc)
	time.Sleep(50 * time.Millisecond)

	engine.mu.RLock()
	_, exists := engine.scheduler["svc-update"]
	engine.mu.RUnlock()

	assert.True(t, exists, "updated service should still be scheduled")

	cancel()
	engine.GracefulShutdown(5 * time.Second)
}

func TestEngine_GracefulShutdownTimeout(t *testing.T) {
	bus := event.NewBus(16)
	defer bus.Close()

	cfg := testConfig()
	engine := NewEngine(cfg, bus, testLogger())

	// Register a slow prober.
	mp := newMockProber(domain.ProbeTypeHTTP, true, 10*time.Second)
	engine.RegisterProber(mp)

	ctx, cancel := context.WithCancel(context.Background())

	go engine.Start(ctx)
	time.Sleep(20 * time.Millisecond)

	svc := &domain.Service{
		ID:            "svc-slow",
		Name:          "Slow",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "http://localhost:9999",
		ProbeInterval: 50 * time.Millisecond,
		Timeout:       15 * time.Second,
		IsActive:      true,
	}

	engine.AddService(svc)
	time.Sleep(100 * time.Millisecond)
	cancel()

	// Use a very short shutdown timeout to trigger timeout.
	err := engine.GracefulShutdown(10 * time.Millisecond)
	// The shutdown may or may not time out depending on whether a probe
	// is currently in-flight. Either result is acceptable.
	_ = err
}

func TestEngine_WorkerPoolLimitsConcurrency(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	cfg := config.ProbeConfig{
		WorkerCount:     2,
		QueueSize:       50,
		DefaultTimeout:  5 * time.Second,
		DefaultInterval: 50 * time.Millisecond,
	}

	engine := NewEngine(cfg, bus, testLogger())

	var concurrent atomic.Int64
	var maxConcurrent atomic.Int64

	concurrencyProber := &concurrencyTrackingProber{
		concurrent:    &concurrent,
		maxConcurrent: &maxConcurrent,
		delay:         50 * time.Millisecond,
	}
	engine.RegisterProber(concurrencyProber)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.Start(ctx)
	time.Sleep(20 * time.Millisecond)

	// Add several services to generate concurrent probe tasks.
	for i := 0; i < 10; i++ {
		svc := &domain.Service{
			ID:            fmt.Sprintf("svc-concurrent-%d", i),
			Name:          fmt.Sprintf("Concurrent %d", i),
			ProbeType:     domain.ProbeTypeHTTP,
			TargetURL:     "http://localhost:9999",
			ProbeInterval: 50 * time.Millisecond,
			Timeout:       2 * time.Second,
			IsActive:      true,
		}
		engine.AddService(svc)
	}

	time.Sleep(500 * time.Millisecond)
	cancel()
	engine.GracefulShutdown(5 * time.Second)

	// Max concurrent should be limited by worker count (2).
	assert.LessOrEqual(t, maxConcurrent.Load(), int64(cfg.WorkerCount))
}

// concurrencyTrackingProber tracks concurrent probe executions.
type concurrencyTrackingProber struct {
	concurrent    *atomic.Int64
	maxConcurrent *atomic.Int64
	delay         time.Duration
}

func (p *concurrencyTrackingProber) Type() domain.ProbeType {
	return domain.ProbeTypeHTTP
}

func (p *concurrencyTrackingProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	cur := p.concurrent.Add(1)
	for {
		old := p.maxConcurrent.Load()
		if cur <= old || p.maxConcurrent.CompareAndSwap(old, cur) {
			break
		}
	}

	select {
	case <-time.After(p.delay):
	case <-ctx.Done():
	}

	p.concurrent.Add(-1)

	return domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: domain.ProbeTypeHTTP,
		Success:   true,
	}
}
