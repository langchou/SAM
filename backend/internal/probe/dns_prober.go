package probe

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jonty/sam/internal/domain"
)

// DNSQueryType represents the type of DNS query to perform.
type DNSQueryType string

const (
	// DNSQueryA represents an A record query.
	DNSQueryA DNSQueryType = "A"
	// DNSQueryAAAA represents an AAAA record query.
	DNSQueryAAAA DNSQueryType = "AAAA"
	// DNSQueryCNAME represents a CNAME record query.
	DNSQueryCNAME DNSQueryType = "CNAME"
	// DNSQueryMX represents an MX record query.
	DNSQueryMX DNSQueryType = "MX"
)

// DNSProber probes DNS resolution.
type DNSProber struct {
	defaultTimeout time.Duration
}

// NewDNSProber creates a new DNS prober with the given default timeout.
func NewDNSProber(timeout time.Duration) *DNSProber {
	return &DNSProber{
		defaultTimeout: timeout,
	}
}

// Type returns the probe type for DNS probers.
func (p *DNSProber) Type() domain.ProbeType {
	return domain.ProbeTypeDNS
}

// Probe executes a DNS resolution probe against the given target.
// The target.Address should be the domain name to resolve.
// Optional target.Metadata fields:
//   - "query_type": one of "A", "AAAA", "CNAME", "MX" (default: "A")
//   - "dns_server": specific DNS server to use (e.g., "8.8.8.8:53")
//   - "expected": expected result to validate against
func (p *DNSProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	result := domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: domain.ProbeTypeDNS,
		Metadata:  make(map[string]string),
	}

	timeout := target.Timeout
	if timeout == 0 {
		timeout = p.defaultTimeout
	}

	hostname := target.Address
	if hostname == "" {
		result.ErrorMsg = "hostname is required"
		return result
	}

	queryType := DNSQueryA
	if qt, ok := target.Metadata["query_type"]; ok {
		queryType = DNSQueryType(strings.ToUpper(qt))
	}
	result.Metadata["query_type"] = string(queryType)
	result.Metadata["hostname"] = hostname

	// Build resolver with optional custom DNS server.
	resolver := &net.Resolver{
		PreferGo: true,
	}
	if dnsServer, ok := target.Metadata["dns_server"]; ok && dnsServer != "" {
		resolver.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: timeout}
			return d.DialContext(ctx, "udp", dnsServer)
		}
		result.Metadata["dns_server"] = dnsServer
	}

	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()

	switch queryType {
	case DNSQueryA:
		result = p.queryA(queryCtx, resolver, hostname, result)
	case DNSQueryAAAA:
		result = p.queryAAAA(queryCtx, resolver, hostname, result)
	case DNSQueryCNAME:
		result = p.queryCNAME(queryCtx, resolver, hostname, result)
	case DNSQueryMX:
		result = p.queryMX(queryCtx, resolver, hostname, result)
	default:
		result.ErrorMsg = fmt.Sprintf("unsupported query type: %s", queryType)
		return result
	}

	latency := time.Since(start)
	result.LatencyMs = float64(latency.Microseconds()) / 1000.0

	// Validate expected result if provided.
	if expected, ok := target.Metadata["expected"]; ok && expected != "" && result.Success {
		if answers, ok := result.Metadata["answers"]; ok {
			if !strings.Contains(answers, expected) {
				result.Success = false
				result.ErrorMsg = fmt.Sprintf("expected %q in answers but got %q", expected, answers)
			}
		}
	}

	return result
}

// queryA performs an A record DNS lookup.
func (p *DNSProber) queryA(ctx context.Context, resolver *net.Resolver, hostname string, result domain.ProbeResult) domain.ProbeResult {
	ips, err := resolver.LookupHost(ctx, hostname)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("dns A lookup failed: %s", err)
		return result
	}

	// Filter for IPv4 addresses.
	var ipv4Addrs []string
	for _, ip := range ips {
		if net.ParseIP(ip).To4() != nil {
			ipv4Addrs = append(ipv4Addrs, ip)
		}
	}

	if len(ipv4Addrs) == 0 {
		result.ErrorMsg = "no A records found"
		return result
	}

	result.Success = true
	result.Metadata["answers"] = strings.Join(ipv4Addrs, ",")
	result.Metadata["answer_count"] = fmt.Sprintf("%d", len(ipv4Addrs))

	return result
}

// queryAAAA performs an AAAA record DNS lookup.
func (p *DNSProber) queryAAAA(ctx context.Context, resolver *net.Resolver, hostname string, result domain.ProbeResult) domain.ProbeResult {
	ips, err := resolver.LookupHost(ctx, hostname)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("dns AAAA lookup failed: %s", err)
		return result
	}

	// Filter for IPv6 addresses.
	var ipv6Addrs []string
	for _, ip := range ips {
		parsed := net.ParseIP(ip)
		if parsed != nil && parsed.To4() == nil {
			ipv6Addrs = append(ipv6Addrs, ip)
		}
	}

	if len(ipv6Addrs) == 0 {
		result.ErrorMsg = "no AAAA records found"
		return result
	}

	result.Success = true
	result.Metadata["answers"] = strings.Join(ipv6Addrs, ",")
	result.Metadata["answer_count"] = fmt.Sprintf("%d", len(ipv6Addrs))

	return result
}

// queryCNAME performs a CNAME record DNS lookup.
func (p *DNSProber) queryCNAME(ctx context.Context, resolver *net.Resolver, hostname string, result domain.ProbeResult) domain.ProbeResult {
	cname, err := resolver.LookupCNAME(ctx, hostname)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("dns CNAME lookup failed: %s", err)
		return result
	}

	if cname == "" {
		result.ErrorMsg = "no CNAME record found"
		return result
	}

	result.Success = true
	result.Metadata["answers"] = cname
	result.Metadata["answer_count"] = "1"

	return result
}

// queryMX performs an MX record DNS lookup.
func (p *DNSProber) queryMX(ctx context.Context, resolver *net.Resolver, hostname string, result domain.ProbeResult) domain.ProbeResult {
	mxRecords, err := resolver.LookupMX(ctx, hostname)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("dns MX lookup failed: %s", err)
		return result
	}

	if len(mxRecords) == 0 {
		result.ErrorMsg = "no MX records found"
		return result
	}

	var answers []string
	for _, mx := range mxRecords {
		answers = append(answers, fmt.Sprintf("%s:%d", mx.Host, mx.Pref))
	}

	result.Success = true
	result.Metadata["answers"] = strings.Join(answers, ",")
	result.Metadata["answer_count"] = fmt.Sprintf("%d", len(mxRecords))

	return result
}
