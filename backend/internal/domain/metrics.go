package domain

import (
	"context"
	"time"
)

// Granularity represents the time bucket size for metrics queries.
type Granularity string

const (
	// GranularityRaw queries raw probe results without aggregation.
	GranularityRaw Granularity = "raw"
	// Granularity5m queries 5-minute aggregated buckets.
	Granularity5m Granularity = "5m"
	// Granularity1h queries 1-hour aggregated buckets.
	Granularity1h Granularity = "1h"
)

// MetricsQuery defines the parameters for querying probe metrics.
type MetricsQuery struct {
	ServiceID   string      `json:"service_id"`
	From        time.Time   `json:"from"`
	To          time.Time   `json:"to"`
	Granularity Granularity `json:"granularity"`
	Limit       int         `json:"limit,omitempty"`
}

// MetricsDataPoint represents a single data point in a metrics query result.
type MetricsDataPoint struct {
	Time            time.Time `json:"time"`
	TotalProbes     int       `json:"total_probes"`
	SuccessCount    int       `json:"success_count"`
	AvailabilityPct float64   `json:"availability_pct"`
	AvgLatencyMs    float64   `json:"avg_latency_ms"`
	P95LatencyMs    float64   `json:"p95_latency_ms,omitempty"`
	P99LatencyMs    float64   `json:"p99_latency_ms,omitempty"`
	MinLatencyMs    float64   `json:"min_latency_ms,omitempty"`
	MaxLatencyMs    float64   `json:"max_latency_ms,omitempty"`
}

// MetricsResult holds the result of a metrics query.
type MetricsResult struct {
	ServiceID   string             `json:"service_id"`
	From        time.Time          `json:"from"`
	To          time.Time          `json:"to"`
	Granularity Granularity        `json:"granularity"`
	DataPoints  []MetricsDataPoint `json:"data_points"`
}

// AggregateQuery defines the parameters for querying aggregated service statistics.
type AggregateQuery struct {
	ServiceID string    `json:"service_id"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
}

// AggregateResult holds aggregated statistics for a service.
type AggregateResult struct {
	ServiceID       string  `json:"service_id"`
	TotalProbes     int     `json:"total_probes"`
	SuccessCount    int     `json:"success_count"`
	AvailabilityPct float64 `json:"availability_pct"`
	AvgLatencyMs    float64 `json:"avg_latency_ms"`
	P95LatencyMs    float64 `json:"p95_latency_ms"`
	P99LatencyMs    float64 `json:"p99_latency_ms"`
	MinLatencyMs    float64 `json:"min_latency_ms"`
	MaxLatencyMs    float64 `json:"max_latency_ms"`
}

// MetricsRepository defines the storage operations for probe metrics.
type MetricsRepository interface {
	// WriteProbeResult writes a single probe result.
	WriteProbeResult(ctx context.Context, result *ProbeResult) error
	// WriteBatch writes multiple probe results in a single batch.
	WriteBatch(ctx context.Context, results []*ProbeResult) error
	// Query retrieves metrics data points for the given query parameters.
	Query(ctx context.Context, q MetricsQuery) (*MetricsResult, error)
	// Aggregate retrieves aggregated statistics for the given query parameters.
	Aggregate(ctx context.Context, q AggregateQuery) (*AggregateResult, error)
}
