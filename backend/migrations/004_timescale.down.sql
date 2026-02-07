-- 004_timescale.down.sql
-- Drop TimescaleDB hypertables, views, and policies

-- Remove retention policies (ignore errors if they don't exist)
SELECT remove_retention_policy('probe_results_1h', if_exists => true);
SELECT remove_retention_policy('probe_results_5m', if_exists => true);
SELECT remove_retention_policy('probe_results', if_exists => true);

-- Remove continuous aggregate policies
SELECT remove_continuous_aggregate_policy('probe_results_1h', if_not_exists => true);
SELECT remove_continuous_aggregate_policy('probe_results_5m', if_not_exists => true);

-- Drop continuous aggregate views
DROP MATERIALIZED VIEW IF EXISTS probe_results_1h;
DROP MATERIALIZED VIEW IF EXISTS probe_results_5m;

-- Drop hypertables
DROP TABLE IF EXISTS heartbeats;
DROP TABLE IF EXISTS probe_results;
