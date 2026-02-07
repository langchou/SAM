package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

func newTestCollector(t *testing.T, eventBus *event.Bus) (*Collector, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	logger := slog.Default()
	c := NewCollector(reg, eventBus, logger)
	return c, reg
}

func TestNewCollector_RegistersAllMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	logger := slog.Default()
	c := NewCollector(reg, nil, logger)

	require.NotNil(t, c.ProbesTotal)
	require.NotNil(t, c.ProbeLatency)
	require.NotNil(t, c.HTTPRequestsTotal)
	require.NotNil(t, c.HTTPRequestDuration)
	require.NotNil(t, c.ServicesTotal)
	require.NotNil(t, c.ActiveWebSocketConnections)
	require.NotNil(t, c.AlertsFiring)

	// Verify metrics are gathered from the registry.
	families, err := reg.Gather()
	require.NoError(t, err)
	// Some metric families may not have been observed yet,
	// but the registration itself should succeed without panicking.
	_ = families
}

func TestCollector_RecordProbeResult(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	c, reg := newTestCollector(t, bus)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		_ = c.Run(ctx)
	}()

	// Give the subscriber time to register.
	time.Sleep(10 * time.Millisecond)

	// Publish a successful probe result.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			ServiceID: "svc-123",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   true,
			LatencyMs: 150.0,
		},
	})

	// Publish a failed probe result.
	bus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: time.Now(),
		Data: domain.ProbeResult{
			ServiceID: "svc-123",
			ProbeType: domain.ProbeTypeHTTP,
			Success:   false,
			LatencyMs: 5000.0,
		},
	})

	// Give the collector time to process.
	time.Sleep(50 * time.Millisecond)
	cancel()

	families, err := reg.Gather()
	require.NoError(t, err)

	// Check probes total counter.
	probesFamily := findFamily(families, "sam_probes_total")
	require.NotNil(t, probesFamily, "sam_probes_total metric family not found")
	assert.Len(t, probesFamily.Metric, 2) // success + failure

	// Check probe latency histogram.
	latencyFamily := findFamily(families, "sam_probe_latency_seconds")
	require.NotNil(t, latencyFamily, "sam_probe_latency_seconds metric family not found")
	assert.NotEmpty(t, latencyFamily.Metric)
}

func TestCollector_AlertMetrics(t *testing.T) {
	bus := event.NewBus(64)
	defer bus.Close()

	c, reg := newTestCollector(t, bus)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		_ = c.Run(ctx)
	}()

	time.Sleep(10 * time.Millisecond)

	// Fire two alerts.
	bus.Publish(event.Event{
		Type:      event.EventAlertFired,
		Timestamp: time.Now(),
		Data:      map[string]string{"rule_id": "rule-1"},
	})
	bus.Publish(event.Event{
		Type:      event.EventAlertFired,
		Timestamp: time.Now(),
		Data:      map[string]string{"rule_id": "rule-2"},
	})

	time.Sleep(50 * time.Millisecond)

	// Resolve one.
	bus.Publish(event.Event{
		Type:      event.EventAlertResolved,
		Timestamp: time.Now(),
		Data:      map[string]string{"rule_id": "rule-1"},
	})

	time.Sleep(50 * time.Millisecond)
	cancel()

	families, err := reg.Gather()
	require.NoError(t, err)

	alertsFamily := findFamily(families, "sam_alerts_firing")
	require.NotNil(t, alertsFamily, "sam_alerts_firing metric family not found")
	require.NotEmpty(t, alertsFamily.Metric)
	// 2 fired - 1 resolved = 1 firing.
	assert.Equal(t, float64(1), alertsFamily.Metric[0].GetGauge().GetValue())
}

func TestMiddleware_RecordsRequestMetrics(t *testing.T) {
	c, reg := newTestCollector(t, nil)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mw := Middleware(c)(handler)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	rr := httptest.NewRecorder()
	mw.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	families, err := reg.Gather()
	require.NoError(t, err)

	httpFamily := findFamily(families, "sam_http_requests_total")
	require.NotNil(t, httpFamily, "sam_http_requests_total metric family not found")
	require.NotEmpty(t, httpFamily.Metric)

	durationFamily := findFamily(families, "sam_http_request_duration_seconds")
	require.NotNil(t, durationFamily, "sam_http_request_duration_seconds metric family not found")
	require.NotEmpty(t, durationFamily.Metric)
}

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"/api/v1/services", "/api/v1/services"},
		{"/api/v1/services/550e8400-e29b-41d4-a716-446655440000", "/api/v1/services/:id"},
		{"/api/v1/services/12345", "/api/v1/services/:id"},
		{"/health", "/health"},
		{"/", "/"},
		{"/api/v1/services/550e8400-e29b-41d4-a716-446655440000/metrics", "/api/v1/services/:id/metrics"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizePath(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsUUID(t *testing.T) {
	assert.True(t, isUUID("550e8400-e29b-41d4-a716-446655440000"))
	assert.True(t, isUUID("ABCDEF00-1234-5678-9ABC-DEF012345678"))
	assert.False(t, isUUID("not-a-uuid"))
	assert.False(t, isUUID("123"))
	assert.False(t, isUUID(""))
}

func findFamily(families []*dto.MetricFamily, name string) *dto.MetricFamily {
	for _, f := range families {
		if f.GetName() == name {
			return f
		}
	}
	return nil
}
