// Package metrics provides Prometheus metrics collection and HTTP middleware
// for instrumenting the SAM application.
package metrics

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// Collector holds all Prometheus metrics for the SAM application and
// subscribes to the event bus to automatically track probe results.
type Collector struct {
	// Probe metrics.
	ProbesTotal       *prometheus.CounterVec
	ProbeLatency      *prometheus.HistogramVec

	// HTTP metrics.
	HTTPRequestsTotal    *prometheus.CounterVec
	HTTPRequestDuration  *prometheus.HistogramVec

	// Gauge metrics.
	ServicesTotal              *prometheus.GaugeVec
	ActiveWebSocketConnections prometheus.Gauge
	AlertsFiring               prometheus.Gauge

	eventBus *event.Bus
	logger   *slog.Logger
}

// NewCollector creates a new metrics Collector and registers all metrics
// with the provided Prometheus registerer. Pass nil for the registerer to
// use prometheus.DefaultRegisterer.
func NewCollector(reg prometheus.Registerer, eventBus *event.Bus, logger *slog.Logger) *Collector {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}

	c := &Collector{
		ProbesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "sam_probes_total",
			Help: "Total number of probe executions.",
		}, []string{"service_id", "probe_type", "status"}),

		ProbeLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "sam_probe_latency_seconds",
			Help:    "Probe latency in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}, []string{"service_id", "probe_type"}),

		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "sam_http_requests_total",
			Help: "Total number of HTTP requests.",
		}, []string{"method", "path", "status_code"}),

		HTTPRequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "sam_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{"method", "path"}),

		ServicesTotal: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "sam_services_total",
			Help: "Total number of monitored services by status.",
		}, []string{"status"}),

		ActiveWebSocketConnections: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "sam_active_websocket_connections",
			Help: "Number of active WebSocket connections.",
		}),

		AlertsFiring: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "sam_alerts_firing",
			Help: "Number of currently firing alerts.",
		}),

		eventBus: eventBus,
		logger:   logger,
	}

	reg.MustRegister(
		c.ProbesTotal,
		c.ProbeLatency,
		c.HTTPRequestsTotal,
		c.HTTPRequestDuration,
		c.ServicesTotal,
		c.ActiveWebSocketConnections,
		c.AlertsFiring,
	)

	return c
}

// Run subscribes to probe completed events and records metrics.
// It blocks until the context is cancelled.
func (c *Collector) Run(ctx context.Context) error {
	if c.eventBus == nil {
		<-ctx.Done()
		return nil
	}

	probeCh := c.eventBus.Subscribe(event.EventProbeCompleted)
	alertFiredCh := c.eventBus.Subscribe(event.EventAlertFired)
	alertResolvedCh := c.eventBus.Subscribe(event.EventAlertResolved)

	c.logger.Info("metrics collector started")

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("metrics collector stopping")
			return nil

		case evt, ok := <-probeCh:
			if !ok {
				return nil
			}
			c.recordProbeResult(evt)

		case _, ok := <-alertFiredCh:
			if !ok {
				return nil
			}
			c.AlertsFiring.Inc()

		case _, ok := <-alertResolvedCh:
			if !ok {
				return nil
			}
			c.AlertsFiring.Dec()
		}
	}
}

// recordProbeResult extracts the probe result from the event and records metrics.
func (c *Collector) recordProbeResult(evt event.Event) {
	result, ok := evt.Data.(domain.ProbeResult)
	if !ok {
		c.logger.Warn("unexpected event data type in metrics collector")
		return
	}

	status := "failure"
	if result.Success {
		status = "success"
	}

	probeType := string(result.ProbeType)

	c.ProbesTotal.WithLabelValues(result.ServiceID, probeType, status).Inc()
	c.ProbeLatency.WithLabelValues(result.ServiceID, probeType).Observe(result.LatencyMs / 1000.0)
}
