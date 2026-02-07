package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

// mockMetricsRepository provides an in-memory mock of domain.MetricsRepository.
type mockMetricsRepository struct {
	queryResult     *domain.MetricsResult
	aggregateResult *domain.AggregateResult
	queryErr        error
	aggregateErr    error
}

func (m *mockMetricsRepository) WriteProbeResult(_ context.Context, _ *domain.ProbeResult) error {
	return nil
}

func (m *mockMetricsRepository) WriteBatch(_ context.Context, _ []*domain.ProbeResult) error {
	return nil
}

func (m *mockMetricsRepository) Query(_ context.Context, q domain.MetricsQuery) (*domain.MetricsResult, error) {
	if m.queryErr != nil {
		return nil, m.queryErr
	}
	if m.queryResult != nil {
		return m.queryResult, nil
	}
	return &domain.MetricsResult{
		ServiceID:   q.ServiceID,
		From:        q.From,
		To:          q.To,
		Granularity: q.Granularity,
		DataPoints:  []domain.MetricsDataPoint{},
	}, nil
}

func (m *mockMetricsRepository) Aggregate(_ context.Context, q domain.AggregateQuery) (*domain.AggregateResult, error) {
	if m.aggregateErr != nil {
		return nil, m.aggregateErr
	}
	if m.aggregateResult != nil {
		return m.aggregateResult, nil
	}
	return &domain.AggregateResult{
		ServiceID:       q.ServiceID,
		TotalProbes:     100,
		SuccessCount:    99,
		AvailabilityPct: 99.0,
		AvgLatencyMs:    42.5,
		P95LatencyMs:    85.0,
		P99LatencyMs:    120.0,
		MinLatencyMs:    5.0,
		MaxLatencyMs:    200.0,
	}, nil
}

func metricsTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func setupMetricsRouter(h *MetricsHandler) *chi.Mux {
	r := chi.NewRouter()
	r.Get("/api/v1/services/{id}/metrics", h.GetMetrics)
	r.Get("/api/v1/services/{id}/uptime", h.GetUptime)
	r.Get("/api/v1/services/{id}/latency", h.GetLatency)
	r.Get("/api/v1/dashboard/overview", h.DashboardOverview)
	return r
}

func TestMetricsHandler_GetMetrics(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		expectStatus int
	}{
		{
			name:         "with time range and granularity",
			url:          "/api/v1/services/svc-1/metrics?from=2026-02-05T00:00:00Z&to=2026-02-06T00:00:00Z&granularity=5m",
			expectStatus: http.StatusOK,
		},
		{
			name:         "default time range",
			url:          "/api/v1/services/svc-1/metrics",
			expectStatus: http.StatusOK,
		},
		{
			name:         "raw granularity",
			url:          "/api/v1/services/svc-1/metrics?from=2026-02-05T00:00:00Z&to=2026-02-06T00:00:00Z&granularity=raw",
			expectStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &mockMetricsRepository{}
			handler := NewMetricsHandler(mockRepo, nil, metricsTestLogger())

			router := setupMetricsRouter(handler)
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			assert.Equal(t, tt.expectStatus, w.Code)

			if tt.expectStatus == http.StatusOK {
				var resp Response
				err := json.NewDecoder(w.Body).Decode(&resp)
				require.NoError(t, err)
				assert.NotNil(t, resp.Data)
			}
		})
	}
}

func TestMetricsHandler_GetUptime(t *testing.T) {
	mockRepo := &mockMetricsRepository{
		aggregateResult: &domain.AggregateResult{
			ServiceID:       "svc-1",
			TotalProbes:     1000,
			SuccessCount:    999,
			AvailabilityPct: 99.9,
		},
	}

	handler := NewMetricsHandler(mockRepo, nil, metricsTestLogger())
	router := setupMetricsRouter(handler)

	from := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Format(time.RFC3339)

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/services/svc-1/uptime?from="+from+"&to="+to, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp Response
	err := json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	assert.NotNil(t, resp.Data)

	data, ok := resp.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 99.9, data["availability_pct"])
}

func TestMetricsHandler_GetLatency(t *testing.T) {
	mockRepo := &mockMetricsRepository{
		aggregateResult: &domain.AggregateResult{
			ServiceID:    "svc-1",
			AvgLatencyMs: 42.5,
			P95LatencyMs: 85.0,
			P99LatencyMs: 120.0,
			MinLatencyMs: 5.0,
			MaxLatencyMs: 200.0,
		},
	}

	handler := NewMetricsHandler(mockRepo, nil, metricsTestLogger())
	router := setupMetricsRouter(handler)

	from := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Format(time.RFC3339)

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/services/svc-1/latency?from="+from+"&to="+to, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp Response
	err := json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)

	data, ok := resp.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 42.5, data["avg_latency_ms"])
	assert.Equal(t, 85.0, data["p95_latency_ms"])
	assert.Equal(t, 120.0, data["p99_latency_ms"])
}

func TestMetricsHandler_DashboardOverview(t *testing.T) {
	// Dashboard overview uses status tracker (which requires Redis).
	// For this test, we pass nil for the status tracker and test
	// that the endpoint works with default time range.
	// The actual status tracker integration is tested separately.

	// Since DashboardOverview calls statusTracker.GetAllStatuses, we
	// need a non-nil tracker. For this unit test we test the time parsing
	// and error path.
	mockRepo := &mockMetricsRepository{}
	handler := NewMetricsHandler(mockRepo, nil, metricsTestLogger())
	router := setupMetricsRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Will get 500 since statusTracker is nil.
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestParseTimeRange(t *testing.T) {
	tests := []struct {
		name      string
		from      string
		to        string
		expectErr bool
	}{
		{
			name:      "valid RFC3339",
			from:      "2026-02-05T00:00:00Z",
			to:        "2026-02-06T00:00:00Z",
			expectErr: false,
		},
		{
			name:      "empty defaults to 24h",
			from:      "",
			to:        "",
			expectErr: false,
		},
		{
			name:      "invalid from",
			from:      "not-a-date",
			to:        "2026-02-06T00:00:00Z",
			expectErr: true,
		},
		{
			name:      "invalid to",
			from:      "2026-02-05T00:00:00Z",
			to:        "not-a-date",
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?from="+tt.from+"&to="+tt.to, nil)
			from, to, err := parseTimeRange(req)

			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.False(t, from.IsZero())
				assert.False(t, to.IsZero())
				assert.True(t, to.After(from))
			}
		})
	}
}

func TestParseGranularity(t *testing.T) {
	tests := []struct {
		input    string
		expected domain.Granularity
	}{
		{"5m", domain.Granularity5m},
		{"1h", domain.Granularity1h},
		{"raw", domain.GranularityRaw},
		{"", domain.GranularityRaw},
		{"unknown", domain.GranularityRaw},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, parseGranularity(tt.input))
		})
	}
}
