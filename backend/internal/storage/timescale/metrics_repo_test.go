package timescale

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

// mockMetricsRepo is an in-memory mock of domain.MetricsRepository for testing
// the batch writer without a real database.
type mockMetricsRepo struct {
	mu      sync.Mutex
	results []*domain.ProbeResult
	batches []int // sizes of each batch written
	err     error
}

func (m *mockMetricsRepo) WriteProbeResult(_ context.Context, result *domain.ProbeResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.results = append(m.results, result)
	m.batches = append(m.batches, 1)
	return nil
}

func (m *mockMetricsRepo) WriteBatch(_ context.Context, results []*domain.ProbeResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.results = append(m.results, results...)
	m.batches = append(m.batches, len(results))
	return nil
}

func (m *mockMetricsRepo) Query(_ context.Context, q domain.MetricsQuery) (*domain.MetricsResult, error) {
	return &domain.MetricsResult{
		ServiceID:   q.ServiceID,
		From:        q.From,
		To:          q.To,
		Granularity: q.Granularity,
	}, nil
}

func (m *mockMetricsRepo) Aggregate(_ context.Context, q domain.AggregateQuery) (*domain.AggregateResult, error) {
	return &domain.AggregateResult{
		ServiceID: q.ServiceID,
	}, nil
}

func (m *mockMetricsRepo) getResults() []*domain.ProbeResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]*domain.ProbeResult, len(m.results))
	copy(cp, m.results)
	return cp
}

func (m *mockMetricsRepo) getBatches() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]int, len(m.batches))
	copy(cp, m.batches)
	return cp
}

func testWriterLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func TestWriter_BatchFlush(t *testing.T) {
	mock := &mockMetricsRepo{}
	writer := NewWriter(mock, 5, 10*time.Second, testWriterLogger())

	ctx, cancel := context.WithCancel(context.Background())

	go writer.Run(ctx)

	// Send exactly batchSize results to trigger a flush.
	for i := 0; i < 5; i++ {
		writer.Write(&domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-1",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
			LatencyMs: float64(i * 10),
		})
	}

	// Wait for the batch to be flushed.
	time.Sleep(200 * time.Millisecond)
	cancel()
	time.Sleep(100 * time.Millisecond)

	results := mock.getResults()
	assert.Len(t, results, 5)

	batches := mock.getBatches()
	// At least one batch of size 5.
	require.NotEmpty(t, batches)
	assert.Equal(t, 5, batches[0])
}

func TestWriter_TimerFlush(t *testing.T) {
	mock := &mockMetricsRepo{}
	writer := NewWriter(mock, 100, 100*time.Millisecond, testWriterLogger())

	ctx, cancel := context.WithCancel(context.Background())

	go writer.Run(ctx)

	// Send fewer results than batchSize.
	for i := 0; i < 3; i++ {
		writer.Write(&domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-1",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
		})
	}

	// Wait for the flush interval.
	time.Sleep(300 * time.Millisecond)
	cancel()
	time.Sleep(100 * time.Millisecond)

	results := mock.getResults()
	assert.Len(t, results, 3)
}

func TestWriter_FlushOnShutdown(t *testing.T) {
	mock := &mockMetricsRepo{}
	writer := NewWriter(mock, 100, 10*time.Second, testWriterLogger())

	ctx, cancel := context.WithCancel(context.Background())

	go writer.Run(ctx)

	// Send a few results (less than batch size, flush interval far away).
	for i := 0; i < 2; i++ {
		writer.Write(&domain.ProbeResult{
			Time:      time.Now(),
			ServiceID: "svc-1",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
		})
	}

	time.Sleep(50 * time.Millisecond)

	// Cancel context to trigger shutdown flush.
	cancel()
	time.Sleep(200 * time.Millisecond)

	results := mock.getResults()
	assert.Len(t, results, 2, "remaining results should be flushed on shutdown")
}

func TestWriter_NonBlockingWrite(t *testing.T) {
	mock := &mockMetricsRepo{}
	// Very small intake buffer.
	writer := NewWriter(mock, 1, 10*time.Second, testWriterLogger())

	// Do not start the writer (nobody consuming intake).
	// Fill the intake buffer.
	writer.Write(&domain.ProbeResult{Time: time.Now(), ServiceID: "s1"})
	writer.Write(&domain.ProbeResult{Time: time.Now(), ServiceID: "s2"})

	// Third write should not block (will be dropped).
	done := make(chan struct{})
	go func() {
		writer.Write(&domain.ProbeResult{Time: time.Now(), ServiceID: "s3"})
		close(done)
	}()

	select {
	case <-done:
		// non-blocking succeeded
	case <-time.After(time.Second):
		t.Fatal("Write blocked when intake was full")
	}
}

func TestWriter_String(t *testing.T) {
	mock := &mockMetricsRepo{}
	writer := NewWriter(mock, 10, 5*time.Second, testWriterLogger())
	assert.Contains(t, writer.String(), "MetricsWriter")
}
