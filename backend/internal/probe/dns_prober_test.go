package probe

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestDNSProber_Type(t *testing.T) {
	p := NewDNSProber(5 * time.Second)
	assert.Equal(t, domain.ProbeTypeDNS, p.Type())
}

func TestDNSProber_QueryA_Localhost(t *testing.T) {
	prober := NewDNSProber(5 * time.Second)

	target := domain.Target{
		Address: "localhost",
		Timeout: 5 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
		},
	}

	result := prober.Probe(context.Background(), target)

	// localhost should resolve to 127.0.0.1 on most systems.
	assert.Equal(t, domain.ProbeTypeDNS, result.ProbeType)
	assert.False(t, result.Time.IsZero())
	assert.GreaterOrEqual(t, result.LatencyMs, float64(0))
	assert.Equal(t, "A", result.Metadata["query_type"])
	assert.Equal(t, "localhost", result.Metadata["hostname"])

	if result.Success {
		assert.Contains(t, result.Metadata["answers"], "127.0.0.1")
	}
}

func TestDNSProber_QueryA_KnownDomain(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
		},
	}

	result := prober.Probe(context.Background(), target)

	require.True(t, result.Success, "expected dns.google A lookup to succeed: %s", result.ErrorMsg)
	assert.NotEmpty(t, result.Metadata["answers"])
	assert.Greater(t, result.LatencyMs, float64(0))
}

func TestDNSProber_QueryA_WithExpectedResult(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
			"expected":   "8.8.8.8",
		},
	}

	result := prober.Probe(context.Background(), target)

	require.True(t, result.Success, "expected dns.google to contain 8.8.8.8: %s", result.ErrorMsg)
	assert.Contains(t, result.Metadata["answers"], "8.8.8.8")
}

func TestDNSProber_QueryA_ExpectedResultMismatch(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
			"expected":   "1.2.3.4",
		},
	}

	result := prober.Probe(context.Background(), target)

	// dns.google should NOT resolve to 1.2.3.4.
	assert.False(t, result.Success)
	assert.Contains(t, result.ErrorMsg, "expected")
}

func TestDNSProber_QueryA_NonexistentDomain(t *testing.T) {
	prober := NewDNSProber(5 * time.Second)

	target := domain.Target{
		Address: "nonexistent.domain.test.invalid",
		Timeout: 5 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
		},
	}

	result := prober.Probe(context.Background(), target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}

func TestDNSProber_DefaultQueryType(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	// No query_type in metadata -- should default to A.
	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
	}

	result := prober.Probe(context.Background(), target)

	assert.Equal(t, "A", result.Metadata["query_type"])
	if result.Success {
		assert.NotEmpty(t, result.Metadata["answers"])
	}
}

func TestDNSProber_EmptyHostname(t *testing.T) {
	prober := NewDNSProber(5 * time.Second)

	target := domain.Target{
		Address: "",
		Timeout: 5 * time.Second,
	}

	result := prober.Probe(context.Background(), target)

	assert.False(t, result.Success)
	assert.Contains(t, result.ErrorMsg, "hostname is required")
}

func TestDNSProber_QueryCNAME(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	// www.google.com typically has a CNAME record.
	target := domain.Target{
		Address: "www.google.com",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "CNAME",
		},
	}

	result := prober.Probe(context.Background(), target)

	assert.Equal(t, "CNAME", result.Metadata["query_type"])
	// CNAME may or may not exist depending on the domain, so we just check it completes.
	assert.False(t, result.Time.IsZero())
	assert.GreaterOrEqual(t, result.LatencyMs, float64(0))
}

func TestDNSProber_QueryMX(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "google.com",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "MX",
		},
	}

	result := prober.Probe(context.Background(), target)

	assert.Equal(t, "MX", result.Metadata["query_type"])
	if result.Success {
		assert.NotEmpty(t, result.Metadata["answers"])
	}
}

func TestDNSProber_UnsupportedQueryType(t *testing.T) {
	prober := NewDNSProber(5 * time.Second)

	target := domain.Target{
		Address: "example.com",
		Timeout: 5 * time.Second,
		Metadata: map[string]string{
			"query_type": "SRV",
		},
	}

	result := prober.Probe(context.Background(), target)

	assert.False(t, result.Success)
	assert.Contains(t, result.ErrorMsg, "unsupported query type")
}

func TestDNSProber_ContextCancelled(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	target := domain.Target{
		Address: "example.com",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
		},
	}

	result := prober.Probe(ctx, target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}

func TestDNSProber_WithCustomDNSServer(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
			"dns_server": "8.8.8.8:53",
		},
	}

	result := prober.Probe(context.Background(), target)

	assert.Equal(t, "8.8.8.8:53", result.Metadata["dns_server"])
	if result.Success {
		assert.NotEmpty(t, result.Metadata["answers"])
	}
}

func TestDNSProber_RecordsLatency(t *testing.T) {
	prober := NewDNSProber(10 * time.Second)

	target := domain.Target{
		Address: "dns.google",
		Timeout: 10 * time.Second,
		Metadata: map[string]string{
			"query_type": "A",
		},
	}

	result := prober.Probe(context.Background(), target)

	if result.Success {
		assert.Greater(t, result.LatencyMs, float64(0))
	}
}
