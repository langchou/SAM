package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestHTTPProber_Type(t *testing.T) {
	p := NewHTTPProber(5 * time.Second)
	assert.Equal(t, domain.ProbeTypeHTTP, p.Type())
}

func TestHTTPProber_Probe(t *testing.T) {
	tests := []struct {
		name           string
		handler        http.HandlerFunc
		target         domain.Target
		expectSuccess  bool
		expectStatus   int
		expectErrorMsg string
	}{
		{
			name: "200 OK",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("OK"))
			},
			target:        domain.Target{Method: "GET"},
			expectSuccess: true,
			expectStatus:  200,
		},
		{
			name: "500 Internal Server Error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			target:         domain.Target{Method: "GET"},
			expectSuccess:  false,
			expectStatus:   500,
			expectErrorMsg: "non-2xx status: 500",
		},
		{
			name: "expected status mismatch",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			target:         domain.Target{Method: "GET", ExpectedStatus: 201},
			expectSuccess:  false,
			expectStatus:   200,
			expectErrorMsg: "expected status 201, got 200",
		},
		{
			name: "expected status match",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusCreated)
			},
			target:        domain.Target{Method: "GET", ExpectedStatus: 201},
			expectSuccess: true,
			expectStatus:  201,
		},
		{
			name: "custom headers sent",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Custom") != "test-value" {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusOK)
			},
			target: domain.Target{
				Method:  "GET",
				Headers: map[string]string{"X-Custom": "test-value"},
			},
			expectSuccess: true,
			expectStatus:  200,
		},
		{
			name: "POST with body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				w.WriteHeader(http.StatusOK)
			},
			target: domain.Target{
				Method: "POST",
				Body:   `{"key":"value"}`,
			},
			expectSuccess: true,
			expectStatus:  200,
		},
		{
			name: "default GET when method empty",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				w.WriteHeader(http.StatusOK)
			},
			target:        domain.Target{},
			expectSuccess: true,
			expectStatus:  200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()

			prober := NewHTTPProber(5 * time.Second)
			tt.target.Address = srv.URL

			result := prober.Probe(context.Background(), tt.target)

			assert.Equal(t, tt.expectSuccess, result.Success)
			assert.Equal(t, tt.expectStatus, result.StatusCode)
			assert.Equal(t, domain.ProbeTypeHTTP, result.ProbeType)
			assert.Greater(t, result.LatencyMs, float64(0))
			assert.False(t, result.Time.IsZero())

			if tt.expectErrorMsg != "" {
				assert.Contains(t, result.ErrorMsg, tt.expectErrorMsg)
			}
		})
	}
}

func TestHTTPProber_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	prober := NewHTTPProber(5 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	target := domain.Target{Address: srv.URL, Method: "GET"}
	result := prober.Probe(ctx, target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}

func TestHTTPProber_InvalidURL(t *testing.T) {
	prober := NewHTTPProber(5 * time.Second)

	target := domain.Target{Address: "http://invalid.test.nonexistent:99999", Method: "GET"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	result := prober.Probe(ctx, target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}

func TestHTTPProber_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	prober := NewHTTPProber(10 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	target := domain.Target{Address: srv.URL, Method: "GET"}
	result := prober.Probe(ctx, target)

	assert.False(t, result.Success)
	assert.NotEmpty(t, result.ErrorMsg)
}

func TestHTTPProber_RecordsLatency(t *testing.T) {
	delay := 50 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	prober := NewHTTPProber(5 * time.Second)
	target := domain.Target{Address: srv.URL, Method: "GET"}

	result := prober.Probe(context.Background(), target)

	require.True(t, result.Success)
	// Latency should be at least the delay duration (in ms).
	assert.GreaterOrEqual(t, result.LatencyMs, float64(delay.Milliseconds())-10)
}
