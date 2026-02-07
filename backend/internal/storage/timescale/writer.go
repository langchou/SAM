package timescale

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jonty/sam/internal/domain"
)

// Writer is a background batch writer that buffers probe results
// and flushes them to the metrics repository in batches.
type Writer struct {
	repo          domain.MetricsRepository
	intake        chan *domain.ProbeResult
	batchSize     int
	flushInterval time.Duration
	logger        *slog.Logger

	done chan struct{}
}

// NewWriter creates a new batch writer that writes to the given repository.
func NewWriter(repo domain.MetricsRepository, batchSize int, flushInterval time.Duration, logger *slog.Logger) *Writer {
	return &Writer{
		repo:          repo,
		intake:        make(chan *domain.ProbeResult, batchSize*2),
		batchSize:     batchSize,
		flushInterval: flushInterval,
		logger:        logger,
		done:          make(chan struct{}),
	}
}

// Write queues a probe result for batch writing. Non-blocking.
func (w *Writer) Write(result *domain.ProbeResult) {
	select {
	case w.intake <- result:
	default:
		w.logger.Warn("metrics writer intake full, dropping result",
			"service_id", result.ServiceID,
		)
	}
}

// Run starts the background batch writing loop. It blocks until
// the context is cancelled, at which point it flushes remaining results.
func (w *Writer) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	var batch []*domain.ProbeResult

	for {
		select {
		case <-ctx.Done():
			// Flush remaining.
			if len(batch) > 0 {
				w.flush(context.Background(), batch)
			}
			// Drain intake channel.
			close(w.done)
			w.drainIntake()
			return nil

		case result := <-w.intake:
			batch = append(batch, result)
			if len(batch) >= w.batchSize {
				w.flush(ctx, batch)
				batch = batch[:0]
			}

		case <-ticker.C:
			if len(batch) > 0 {
				w.flush(ctx, batch)
				batch = batch[:0]
			}
		}
	}
}

// flush writes a batch of results to storage.
func (w *Writer) flush(ctx context.Context, batch []*domain.ProbeResult) {
	if len(batch) == 0 {
		return
	}

	if err := w.repo.WriteBatch(ctx, batch); err != nil {
		w.logger.Error("failed to write metrics batch",
			"error", err,
			"batch_size", len(batch),
		)
		return
	}

	w.logger.Debug("flushed metrics batch", "count", len(batch))
}

// drainIntake reads and flushes any remaining items in the intake channel.
func (w *Writer) drainIntake() {
	var remaining []*domain.ProbeResult
	for {
		select {
		case result := <-w.intake:
			remaining = append(remaining, result)
		default:
			if len(remaining) > 0 {
				if err := w.repo.WriteBatch(context.Background(), remaining); err != nil {
					w.logger.Error("failed to flush remaining metrics on shutdown",
						"error", err,
						"count", len(remaining),
					)
				}
			}
			return
		}
	}
}

// Intake returns the intake channel for direct use if needed.
func (w *Writer) Intake() chan<- *domain.ProbeResult {
	return w.intake
}

// String returns a description of the writer for logging.
func (w *Writer) String() string {
	return fmt.Sprintf("MetricsWriter(batchSize=%d, flushInterval=%v)", w.batchSize, w.flushInterval)
}
