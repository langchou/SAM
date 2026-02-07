// Package probe provides the probe engine, probers, and scheduling logic
// for actively monitoring service availability.
package probe

import (
	"context"

	"github.com/jonty/sam/internal/domain"
)

// Prober defines the interface for executing a probe against a target.
type Prober interface {
	// Type returns the probe type this prober handles.
	Type() domain.ProbeType
	// Probe executes a probe against the given target and returns the result.
	Probe(ctx context.Context, target domain.Target) domain.ProbeResult
}
