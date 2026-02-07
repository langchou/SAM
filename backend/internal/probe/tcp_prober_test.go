package probe

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestTCPProber_Type(t *testing.T) {
	p := NewTCPProber(5 * time.Second)
	assert.Equal(t, domain.ProbeTypeTCP, p.Type())
}

func TestTCPProber_Probe(t *testing.T) {
	tests := []struct {
		name          string
		setupListener bool
		expectSuccess bool
	}{
		{
			name:          "successful connection",
			setupListener: true,
			expectSuccess: true,
		},
		{
			name:          "connection refused",
			setupListener: false,
			expectSuccess: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var addr string

			if tt.setupListener {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				require.NoError(t, err)
				defer ln.Close()

				// Accept connections in background to avoid connection reset.
				go func() {
					for {
						conn, err := ln.Accept()
						if err != nil {
							return
						}
						conn.Close()
					}
				}()

				addr = ln.Addr().String()
			} else {
				// Use a port that is very unlikely to be listening.
				addr = "127.0.0.1:19"
			}

			prober := NewTCPProber(2 * time.Second)
			target := domain.Target{Address: addr}

			result := prober.Probe(context.Background(), target)

			assert.Equal(t, tt.expectSuccess, result.Success)
			assert.Equal(t, domain.ProbeTypeTCP, result.ProbeType)
			assert.False(t, result.Time.IsZero())

			if tt.expectSuccess {
				assert.Empty(t, result.ErrorMsg)
				assert.NotEmpty(t, result.Metadata["remote_addr"])
			} else {
				assert.NotEmpty(t, result.ErrorMsg)
			}
		})
	}
}

func TestTCPProber_WithPortInTarget(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	// Extract host and port.
	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)

	var port int
	_, err = fmt.Sscanf(portStr, "%d", &port)
	require.NoError(t, err)

	prober := NewTCPProber(2 * time.Second)
	target := domain.Target{
		Address: host,
		Port:    port,
	}

	result := prober.Probe(context.Background(), target)

	assert.True(t, result.Success)
	assert.GreaterOrEqual(t, result.LatencyMs, float64(0))
}

func TestTCPProber_ContextTimeout(t *testing.T) {
	// Listen but never accept to simulate a hanging connection.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	// Use a very short context timeout.
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	// Give the context time to expire.
	time.Sleep(5 * time.Millisecond)

	prober := NewTCPProber(10 * time.Second)
	target := domain.Target{Address: ln.Addr().String()}

	result := prober.Probe(ctx, target)

	// The result may or may not succeed depending on timing,
	// but it should complete without hanging.
	_ = result
}

func TestTCPProber_RecordsLatency(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	prober := NewTCPProber(2 * time.Second)
	target := domain.Target{Address: ln.Addr().String()}

	result := prober.Probe(context.Background(), target)

	require.True(t, result.Success)
	assert.GreaterOrEqual(t, result.LatencyMs, float64(0))
}
