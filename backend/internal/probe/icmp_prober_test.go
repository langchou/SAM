package probe

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jonty/sam/internal/domain"
)

func TestICMPProber_Type(t *testing.T) {
	p := NewICMPProber(5*time.Second, 3)
	assert.Equal(t, domain.ProbeTypeICMP, p.Type())
}

func TestICMPProber_DefaultPacketCount(t *testing.T) {
	p := NewICMPProber(5*time.Second, 0)
	assert.Equal(t, 3, p.packetCount)
}

func TestICMPProber_Probe_Localhost(t *testing.T) {
	// Skip if not running with sufficient privileges.
	// ICMP requires either root or udp4 on macOS.
	if os.Getenv("SAM_TEST_ICMP") == "" {
		t.Skip("skipping ICMP test; set SAM_TEST_ICMP=1 to run")
	}

	prober := NewICMPProber(5*time.Second, 3)

	target := domain.Target{
		Address: "127.0.0.1",
		Timeout: 5 * time.Second,
	}

	result := prober.Probe(context.Background(), target)

	assert.True(t, result.Success, "expected localhost ping to succeed: %s", result.ErrorMsg)
	assert.Equal(t, domain.ProbeTypeICMP, result.ProbeType)
	assert.GreaterOrEqual(t, result.LatencyMs, float64(0))
	assert.False(t, result.Time.IsZero())
	assert.NotEmpty(t, result.Metadata["resolved_ip"])
	assert.NotEmpty(t, result.Metadata["packets_sent"])
	assert.NotEmpty(t, result.Metadata["packets_received"])
}

func TestICMPProber_Probe_InvalidHost(t *testing.T) {
	prober := NewICMPProber(2*time.Second, 1)

	target := domain.Target{
		Address: "invalid.host.nonexistent.test",
		Timeout: 2 * time.Second,
	}

	result := prober.Probe(context.Background(), target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
	assert.Contains(t, result.ErrorMsg, "dns lookup")
}

func TestICMPProber_Probe_ContextCancelled(t *testing.T) {
	prober := NewICMPProber(10*time.Second, 5)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	target := domain.Target{
		Address: "127.0.0.1",
		Timeout: 10 * time.Second,
	}

	result := prober.Probe(ctx, target)

	// With context cancelled, the probe should not succeed (or error gracefully).
	// Either the DNS lookup or the first ping iteration should catch the cancellation.
	assert.False(t, result.Success)
}

func TestICMPProber_Probe_UnreachableHost(t *testing.T) {
	if os.Getenv("SAM_TEST_ICMP") == "" {
		t.Skip("skipping ICMP test; set SAM_TEST_ICMP=1 to run")
	}

	prober := NewICMPProber(1*time.Second, 1)

	// Use a non-routable address to trigger a failure.
	target := domain.Target{
		Address: "192.0.2.1",
		Timeout: 1 * time.Second,
	}

	result := prober.Probe(context.Background(), target)

	// Should fail because the host is unreachable.
	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}
