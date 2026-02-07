package probe

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/jonty/sam/internal/domain"
)

// TCPProber probes TCP port reachability.
type TCPProber struct {
	defaultTimeout time.Duration
}

// NewTCPProber creates a new TCP prober with the given default timeout.
func NewTCPProber(timeout time.Duration) *TCPProber {
	return &TCPProber{
		defaultTimeout: timeout,
	}
}

// Type returns the probe type for TCP probers.
func (p *TCPProber) Type() domain.ProbeType {
	return domain.ProbeTypeTCP
}

// Probe executes a TCP connection probe against the given target.
func (p *TCPProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	result := domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: domain.ProbeTypeTCP,
		Metadata:  make(map[string]string),
	}

	timeout := target.Timeout
	if timeout == 0 {
		timeout = p.defaultTimeout
	}

	addr := target.Address
	if target.Port > 0 {
		addr = fmt.Sprintf("%s:%d", target.Address, target.Port)
	}

	dialer := &net.Dialer{
		Timeout: timeout,
	}

	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	latency := time.Since(start)

	result.LatencyMs = float64(latency.Microseconds()) / 1000.0

	if err != nil {
		result.ErrorMsg = fmt.Sprintf("tcp dial failed: %s", err)
		return result
	}
	defer conn.Close()

	result.Success = true
	result.Metadata["remote_addr"] = conn.RemoteAddr().String()

	return result
}
