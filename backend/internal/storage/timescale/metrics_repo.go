// Package timescale provides TimescaleDB implementations for metrics storage.
package timescale

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jonty/sam/internal/domain"
)

// MetricsRepository implements domain.MetricsRepository using TimescaleDB.
type MetricsRepository struct {
	pool *pgxpool.Pool
}

// NewMetricsRepository creates a new metrics repository backed by the given pool.
func NewMetricsRepository(pool *pgxpool.Pool) *MetricsRepository {
	return &MetricsRepository{pool: pool}
}

// WriteProbeResult inserts a single probe result into the probe_results table.
func (r *MetricsRepository) WriteProbeResult(ctx context.Context, result *domain.ProbeResult) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO probe_results (time, service_id, probe_type, success, status_code, latency_ms, error_msg, metadata)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		result.Time,
		result.ServiceID,
		string(result.ProbeType),
		result.Success,
		result.StatusCode,
		result.LatencyMs,
		result.ErrorMsg,
		result.Metadata,
	)
	if err != nil {
		return fmt.Errorf("writing probe result: %w", err)
	}
	return nil
}

// WriteBatch inserts multiple probe results in a single batch operation.
func (r *MetricsRepository) WriteBatch(ctx context.Context, results []*domain.ProbeResult) error {
	if len(results) == 0 {
		return nil
	}

	batch := &pgx.Batch{}
	for _, result := range results {
		batch.Queue(
			`INSERT INTO probe_results (time, service_id, probe_type, success, status_code, latency_ms, error_msg, metadata)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			result.Time,
			result.ServiceID,
			string(result.ProbeType),
			result.Success,
			result.StatusCode,
			result.LatencyMs,
			result.ErrorMsg,
			result.Metadata,
		)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	for i := 0; i < len(results); i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("batch write at index %d: %w", i, err)
		}
	}

	return nil
}

// Query retrieves metrics data points for the given query parameters.
// It selects from the appropriate continuous aggregate view based on granularity.
func (r *MetricsRepository) Query(ctx context.Context, q domain.MetricsQuery) (*domain.MetricsResult, error) {
	var query string

	switch q.Granularity {
	case domain.Granularity5m:
		query = `SELECT bucket, total_probes, success_count, availability_pct,
				        avg_latency_ms, p95_latency_ms, p99_latency_ms, min_latency_ms, max_latency_ms
				 FROM probe_results_5m
				 WHERE service_id = $1 AND bucket >= $2 AND bucket < $3
				 ORDER BY bucket ASC`
	case domain.Granularity1h:
		query = `SELECT bucket, total_probes, success_count, availability_pct,
				        avg_latency_ms, p95_latency_ms, 0, 0, 0
				 FROM probe_results_1h
				 WHERE service_id = $1 AND bucket >= $2 AND bucket < $3
				 ORDER BY bucket ASC`
	default: // raw
		query = `SELECT time, 1, CASE WHEN success THEN 1 ELSE 0 END,
				        CASE WHEN success THEN 100.0 ELSE 0.0 END,
				        latency_ms, latency_ms, latency_ms, latency_ms, latency_ms
				 FROM probe_results
				 WHERE service_id = $1 AND time >= $2 AND time < $3
				 ORDER BY time ASC`
		if q.Limit > 0 {
			query += fmt.Sprintf(" LIMIT %d", q.Limit)
		}
	}

	rows, err := r.pool.Query(ctx, query, q.ServiceID, q.From, q.To)
	if err != nil {
		return nil, fmt.Errorf("querying metrics: %w", err)
	}
	defer rows.Close()

	var dataPoints []domain.MetricsDataPoint
	for rows.Next() {
		var dp domain.MetricsDataPoint
		if err := rows.Scan(
			&dp.Time,
			&dp.TotalProbes,
			&dp.SuccessCount,
			&dp.AvailabilityPct,
			&dp.AvgLatencyMs,
			&dp.P95LatencyMs,
			&dp.P99LatencyMs,
			&dp.MinLatencyMs,
			&dp.MaxLatencyMs,
		); err != nil {
			return nil, fmt.Errorf("scanning metrics row: %w", err)
		}
		dataPoints = append(dataPoints, dp)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterating metrics rows: %w", rows.Err())
	}

	return &domain.MetricsResult{
		ServiceID:   q.ServiceID,
		From:        q.From,
		To:          q.To,
		Granularity: q.Granularity,
		DataPoints:  dataPoints,
	}, nil
}

// Aggregate retrieves aggregated statistics for a service over the given time range.
func (r *MetricsRepository) Aggregate(ctx context.Context, q domain.AggregateQuery) (*domain.AggregateResult, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE success),
			ROUND(100.0 * COUNT(*) FILTER (WHERE success) / GREATEST(COUNT(*), 1), 2),
			COALESCE(AVG(latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(MIN(latency_ms), 0),
			COALESCE(MAX(latency_ms), 0)
		 FROM probe_results
		 WHERE service_id = $1 AND time >= $2 AND time < $3`,
		q.ServiceID, q.From, q.To,
	)

	result := &domain.AggregateResult{ServiceID: q.ServiceID}
	err := row.Scan(
		&result.TotalProbes,
		&result.SuccessCount,
		&result.AvailabilityPct,
		&result.AvgLatencyMs,
		&result.P95LatencyMs,
		&result.P99LatencyMs,
		&result.MinLatencyMs,
		&result.MaxLatencyMs,
	)
	if err != nil {
		return nil, fmt.Errorf("aggregating metrics: %w", err)
	}

	return result, nil
}

// GetDashboardOverview retrieves aggregated statistics for all services
// over the given time range.
func (r *MetricsRepository) GetDashboardOverview(ctx context.Context, from, to time.Time) ([]domain.AggregateResult, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT
			service_id,
			COUNT(*),
			COUNT(*) FILTER (WHERE success),
			ROUND(100.0 * COUNT(*) FILTER (WHERE success) / GREATEST(COUNT(*), 1), 2),
			COALESCE(AVG(latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(MIN(latency_ms), 0),
			COALESCE(MAX(latency_ms), 0)
		 FROM probe_results
		 WHERE time >= $1 AND time < $2
		 GROUP BY service_id
		 ORDER BY service_id`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("querying dashboard overview: %w", err)
	}
	defer rows.Close()

	var results []domain.AggregateResult
	for rows.Next() {
		var r domain.AggregateResult
		if err := rows.Scan(
			&r.ServiceID,
			&r.TotalProbes,
			&r.SuccessCount,
			&r.AvailabilityPct,
			&r.AvgLatencyMs,
			&r.P95LatencyMs,
			&r.P99LatencyMs,
			&r.MinLatencyMs,
			&r.MaxLatencyMs,
		); err != nil {
			return nil, fmt.Errorf("scanning dashboard row: %w", err)
		}
		results = append(results, r)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterating dashboard rows: %w", rows.Err())
	}

	return results, nil
}
