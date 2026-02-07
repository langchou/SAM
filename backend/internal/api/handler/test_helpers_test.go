package handler_test

import (
	"context"
	"sync"

	"github.com/jonty/sam/internal/domain"
)

// mockIngestMetricsRepo is a minimal mock of domain.MetricsRepository for ingest handler tests.
type mockIngestMetricsRepo struct {
	mu       sync.Mutex
	results  []*domain.ProbeResult
	forceErr error
}

func (m *mockIngestMetricsRepo) WriteProbeResult(_ context.Context, result *domain.ProbeResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forceErr != nil {
		return m.forceErr
	}
	cp := *result
	m.results = append(m.results, &cp)
	return nil
}

func (m *mockIngestMetricsRepo) WriteBatch(_ context.Context, results []*domain.ProbeResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forceErr != nil {
		return m.forceErr
	}
	for _, r := range results {
		cp := *r
		m.results = append(m.results, &cp)
	}
	return nil
}

func (m *mockIngestMetricsRepo) Query(_ context.Context, q domain.MetricsQuery) (*domain.MetricsResult, error) {
	return &domain.MetricsResult{
		ServiceID:   q.ServiceID,
		From:        q.From,
		To:          q.To,
		Granularity: q.Granularity,
	}, nil
}

func (m *mockIngestMetricsRepo) Aggregate(_ context.Context, q domain.AggregateQuery) (*domain.AggregateResult, error) {
	return &domain.AggregateResult{
		ServiceID: q.ServiceID,
	}, nil
}

func (m *mockIngestMetricsRepo) writeCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.results)
}

func (m *mockIngestMetricsRepo) getResults() []*domain.ProbeResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]*domain.ProbeResult, len(m.results))
	copy(cp, m.results)
	return cp
}
