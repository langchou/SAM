package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jonty/sam/internal/domain"
)

// HTTPProber probes HTTP/HTTPS endpoints.
type HTTPProber struct {
	client *http.Client
}

// NewHTTPProber creates a new HTTP prober with the given default timeout.
func NewHTTPProber(timeout time.Duration) *HTTPProber {
	return &HTTPProber{
		client: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
				MaxIdleConnsPerHost: 10,
				DisableKeepAlives:   false,
			},
			// Follow redirects by default (up to 10).
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				return nil
			},
		},
	}
}

// Type returns the probe type for HTTP probers.
func (p *HTTPProber) Type() domain.ProbeType {
	return domain.ProbeTypeHTTP
}

// Probe executes an HTTP probe against the given target.
func (p *HTTPProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	result := domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: domain.ProbeTypeHTTP,
		Metadata:  make(map[string]string),
	}

	method := target.Method
	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	if target.Body != "" {
		bodyReader = strings.NewReader(target.Body)
	}

	req, err := http.NewRequestWithContext(ctx, method, target.Address, bodyReader)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("creating request: %s", err)
		return result
	}

	// Apply custom headers.
	for k, v := range target.Headers {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := p.client.Do(req)
	latency := time.Since(start)

	result.LatencyMs = float64(latency.Microseconds()) / 1000.0

	if err != nil {
		result.ErrorMsg = fmt.Sprintf("request failed: %s", err)
		return result
	}
	defer resp.Body.Close()

	// Read and discard body to ensure connection can be reused.
	_, _ = io.Copy(io.Discard, resp.Body)

	result.StatusCode = resp.StatusCode
	result.Metadata["protocol"] = resp.Proto

	// Determine success: if an expected status is set, match it;
	// otherwise any 2xx status is considered success.
	expectedStatus := target.ExpectedStatus
	if expectedStatus > 0 {
		result.Success = resp.StatusCode == expectedStatus
		if !result.Success {
			result.ErrorMsg = fmt.Sprintf("expected status %d, got %d", expectedStatus, resp.StatusCode)
		}
	} else {
		result.Success = resp.StatusCode >= 200 && resp.StatusCode < 300
		if !result.Success {
			result.ErrorMsg = fmt.Sprintf("non-2xx status: %d", resp.StatusCode)
		}
	}

	return result
}
