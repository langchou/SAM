-- 004_timescale.up.sql
-- Create TimescaleDB hypertables, continuous aggregates, and retention policies

CREATE EXTENSION IF NOT EXISTS timescaledb;

-- Probe results time-series table
CREATE TABLE probe_results (
    time        TIMESTAMPTZ NOT NULL,
    service_id  UUID NOT NULL,
    probe_type  VARCHAR(20) NOT NULL,

    success     BOOLEAN NOT NULL,
    status_code INT,
    latency_ms  DOUBLE PRECISION,
    error_msg   TEXT,

    metadata    JSONB DEFAULT '{}'
);

-- Convert to TimescaleDB hypertable, partitioned by time
SELECT create_hypertable('probe_results', 'time');

-- Composite index for high-frequency queries
CREATE INDEX idx_probe_results_service_time
    ON probe_results(service_id, time DESC);

-- Heartbeat data table
CREATE TABLE heartbeats (
    time        TIMESTAMPTZ NOT NULL,
    service_id  UUID NOT NULL,
    agent_id    VARCHAR(255),
    status      VARCHAR(20) NOT NULL,
    metrics     JSONB DEFAULT '{}',
    metadata    JSONB DEFAULT '{}'
);

SELECT create_hypertable('heartbeats', 'time');

CREATE INDEX idx_heartbeats_service
    ON heartbeats(service_id, time DESC);

-- 5-minute continuous aggregate for real-time dashboards
CREATE MATERIALIZED VIEW probe_results_5m
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('5 minutes', time) AS bucket,
    service_id,
    COUNT(*) AS total_probes,
    COUNT(*) FILTER (WHERE success) AS success_count,
    ROUND(100.0 * COUNT(*) FILTER (WHERE success) / NULLIF(COUNT(*), 0), 2) AS availability_pct,
    AVG(latency_ms) AS avg_latency_ms,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms) AS p95_latency_ms,
    PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms) AS p99_latency_ms,
    MIN(latency_ms) AS min_latency_ms,
    MAX(latency_ms) AS max_latency_ms
FROM probe_results
GROUP BY bucket, service_id
WITH NO DATA;

-- 1-hour continuous aggregate for trend charts and SLA calculations
CREATE MATERIALIZED VIEW probe_results_1h
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('1 hour', time) AS bucket,
    service_id,
    COUNT(*) AS total_probes,
    COUNT(*) FILTER (WHERE success) AS success_count,
    ROUND(100.0 * COUNT(*) FILTER (WHERE success) / NULLIF(COUNT(*), 0), 2) AS availability_pct,
    AVG(latency_ms) AS avg_latency_ms,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms) AS p95_latency_ms
FROM probe_results
GROUP BY bucket, service_id
WITH NO DATA;

-- Automatic refresh policies for continuous aggregates
SELECT add_continuous_aggregate_policy('probe_results_5m',
    start_offset => INTERVAL '1 hour',
    end_offset   => INTERVAL '5 minutes',
    schedule_interval => INTERVAL '5 minutes');

SELECT add_continuous_aggregate_policy('probe_results_1h',
    start_offset => INTERVAL '3 hours',
    end_offset   => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour');

-- Data retention policies: raw data 30 days, aggregates longer
SELECT add_retention_policy('probe_results', INTERVAL '30 days');
SELECT add_retention_policy('probe_results_5m', INTERVAL '365 days');
SELECT add_retention_policy('probe_results_1h', INTERVAL '730 days');
