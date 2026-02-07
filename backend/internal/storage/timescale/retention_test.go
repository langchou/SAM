package timescale

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/config"
)

// mockRetentionExecutor is a mock for the RetentionExecutor interface.
type mockRetentionExecutor struct {
	mu             sync.Mutex
	calls          []mockDropChunksCall
	chunksToReturn int64
	errToReturn    error
}

type mockDropChunksCall struct {
	Table     string
	OlderThan time.Time
}

func (m *mockRetentionExecutor) DropChunks(_ context.Context, table string, olderThan time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, mockDropChunksCall{Table: table, OlderThan: olderThan})
	return m.chunksToReturn, m.errToReturn
}

func (m *mockRetentionExecutor) getCalls() []mockDropChunksCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]mockDropChunksCall, len(m.calls))
	copy(cp, m.calls)
	return cp
}

func retentionTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func TestRetentionManager_RunOnce(t *testing.T) {
	executor := &mockRetentionExecutor{
		chunksToReturn: 5,
	}

	cfg := config.RetentionConfig{
		Enabled:  true,
		Period:   30 * 24 * time.Hour,
		Interval: 24 * time.Hour,
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	err := manager.RunOnce(context.Background())
	require.NoError(t, err)

	calls := executor.getCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, "probe_results", calls[0].Table)

	// The cutoff should be approximately 30 days ago.
	expectedCutoff := time.Now().Add(-30 * 24 * time.Hour)
	assert.WithinDuration(t, expectedCutoff, calls[0].OlderThan, time.Minute)
}

func TestRetentionManager_RunOnce_Disabled(t *testing.T) {
	executor := &mockRetentionExecutor{}

	cfg := config.RetentionConfig{
		Enabled:  false,
		Period:   30 * 24 * time.Hour,
		Interval: 24 * time.Hour,
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	err := manager.RunOnce(context.Background())
	require.NoError(t, err)

	// Should not call the executor when disabled.
	calls := executor.getCalls()
	assert.Empty(t, calls)
}

func TestRetentionManager_RunOnce_Error(t *testing.T) {
	executor := &mockRetentionExecutor{
		errToReturn: errors.New("database error"),
	}

	cfg := config.RetentionConfig{
		Enabled:  true,
		Period:   30 * 24 * time.Hour,
		Interval: 24 * time.Hour,
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	// Should not return error (errors are logged, not returned).
	err := manager.RunOnce(context.Background())
	require.NoError(t, err)

	calls := executor.getCalls()
	require.Len(t, calls, 1)
}

func TestRetentionManager_Run_PeriodicCleanup(t *testing.T) {
	executor := &mockRetentionExecutor{
		chunksToReturn: 2,
	}

	cfg := config.RetentionConfig{
		Enabled:  true,
		Period:   30 * 24 * time.Hour,
		Interval: 100 * time.Millisecond, // Short interval for testing.
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		manager.Run(ctx)
		close(done)
	}()

	// Wait for at least 2 cleanup cycles (initial + 1 periodic).
	time.Sleep(350 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retention manager did not stop in time")
	}

	calls := executor.getCalls()
	// Should have at least 2 calls: initial + at least 1 periodic.
	assert.GreaterOrEqual(t, len(calls), 2, "expected at least 2 cleanup calls, got %d", len(calls))

	// All calls should be for the probe_results table.
	for _, call := range calls {
		assert.Equal(t, "probe_results", call.Table)
	}
}

func TestRetentionManager_Run_Disabled(t *testing.T) {
	executor := &mockRetentionExecutor{}

	cfg := config.RetentionConfig{
		Enabled:  false,
		Period:   30 * 24 * time.Hour,
		Interval: 100 * time.Millisecond,
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	done := make(chan struct{})
	go func() {
		manager.Run(context.Background())
		close(done)
	}()

	// Should return immediately when disabled.
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retention manager should have returned immediately when disabled")
	}

	calls := executor.getCalls()
	assert.Empty(t, calls)
}

func TestRetentionManager_Run_ContextCancelled(t *testing.T) {
	executor := &mockRetentionExecutor{
		chunksToReturn: 1,
	}

	cfg := config.RetentionConfig{
		Enabled:  true,
		Period:   30 * 24 * time.Hour,
		Interval: 10 * time.Second, // Long interval.
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		manager.Run(ctx)
		close(done)
	}()

	// Wait for initial cleanup.
	time.Sleep(100 * time.Millisecond)

	// Cancel context.
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retention manager did not stop after context cancellation")
	}

	// Should have had at least the initial cleanup.
	calls := executor.getCalls()
	assert.GreaterOrEqual(t, len(calls), 1)
}

func TestRetentionManager_CustomRetentionPeriod(t *testing.T) {
	executor := &mockRetentionExecutor{
		chunksToReturn: 3,
	}

	// 7-day retention.
	cfg := config.RetentionConfig{
		Enabled:  true,
		Period:   7 * 24 * time.Hour,
		Interval: 24 * time.Hour,
	}

	manager := NewRetentionManager(executor, cfg, retentionTestLogger())

	err := manager.RunOnce(context.Background())
	require.NoError(t, err)

	calls := executor.getCalls()
	require.Len(t, calls, 1)

	// Cutoff should be approximately 7 days ago.
	expectedCutoff := time.Now().Add(-7 * 24 * time.Hour)
	assert.WithinDuration(t, expectedCutoff, calls[0].OlderThan, time.Minute)
}
