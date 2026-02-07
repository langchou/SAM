// Package timescale provides TimescaleDB implementations for metrics storage.
package timescale

import (
	"context"
	"log/slog"
	"time"

	"github.com/jonty/sam/internal/config"
)

// RetentionExecutor defines the interface for executing retention cleanup queries.
// This allows testing without a real database connection.
type RetentionExecutor interface {
	// DropChunks executes the TimescaleDB drop_chunks function for the given
	// table and cutoff time, returning the number of chunks dropped.
	DropChunks(ctx context.Context, table string, olderThan time.Time) (int64, error)
}

// RetentionManager runs periodic data retention cleanup using TimescaleDB
// drop_chunks() for efficient hypertable cleanup.
type RetentionManager struct {
	executor RetentionExecutor
	cfg      config.RetentionConfig
	logger   *slog.Logger
}

// NewRetentionManager creates a new retention manager.
func NewRetentionManager(
	executor RetentionExecutor,
	cfg config.RetentionConfig,
	logger *slog.Logger,
) *RetentionManager {
	return &RetentionManager{
		executor: executor,
		cfg:      cfg,
		logger:   logger,
	}
}

// Run starts the retention cleanup loop. It runs periodically at the configured
// interval and blocks until the context is cancelled.
func (m *RetentionManager) Run(ctx context.Context) error {
	if !m.cfg.Enabled {
		m.logger.Info("data retention is disabled")
		return nil
	}

	m.logger.Info("data retention manager started",
		"period", m.cfg.Period,
		"interval", m.cfg.Interval,
	)

	// Run an initial cleanup at startup.
	m.runCleanup(ctx)

	ticker := time.NewTicker(m.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.logger.Info("data retention manager stopping")
			return nil
		case <-ticker.C:
			m.runCleanup(ctx)
		}
	}
}

// runCleanup performs a single retention cleanup cycle.
func (m *RetentionManager) runCleanup(ctx context.Context) {
	start := time.Now()
	cutoff := time.Now().Add(-m.cfg.Period)

	m.logger.Info("running data retention cleanup",
		"cutoff", cutoff.Format(time.RFC3339),
	)

	chunksDropped, err := m.executor.DropChunks(ctx, "probe_results", cutoff)
	if err != nil {
		m.logger.Error("data retention cleanup failed",
			"error", err,
			"table", "probe_results",
		)
		return
	}

	duration := time.Since(start)
	m.logger.Info("data retention cleanup completed",
		"chunks_dropped", chunksDropped,
		"duration", duration,
		"table", "probe_results",
	)
}

// RunOnce performs a single retention cleanup (useful for testing).
func (m *RetentionManager) RunOnce(ctx context.Context) error {
	if !m.cfg.Enabled {
		return nil
	}
	m.runCleanup(ctx)
	return nil
}
