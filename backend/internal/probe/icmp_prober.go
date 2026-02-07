package probe

import (
	"context"
	"fmt"
	"net"
	"os"
	"runtime"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"

	"github.com/jonty/sam/internal/domain"
)

// ICMPProber probes hosts via ICMP echo (ping).
type ICMPProber struct {
	defaultTimeout time.Duration
	packetCount    int
}

// NewICMPProber creates a new ICMP prober with the given default timeout.
// packetCount controls how many echo requests are sent (default 3).
func NewICMPProber(timeout time.Duration, packetCount int) *ICMPProber {
	if packetCount <= 0 {
		packetCount = 3
	}
	return &ICMPProber{
		defaultTimeout: timeout,
		packetCount:    packetCount,
	}
}

// Type returns the probe type for ICMP probers.
func (p *ICMPProber) Type() domain.ProbeType {
	return domain.ProbeTypeICMP
}

// Probe executes an ICMP echo probe against the given target.
func (p *ICMPProber) Probe(ctx context.Context, target domain.Target) domain.ProbeResult {
	result := domain.ProbeResult{
		Time:      time.Now(),
		ProbeType: domain.ProbeTypeICMP,
		Metadata:  make(map[string]string),
	}

	timeout := target.Timeout
	if timeout == 0 {
		timeout = p.defaultTimeout
	}

	addr := target.Address
	// Resolve hostname to IP.
	ips, err := net.LookupHost(addr)
	if err != nil {
		result.ErrorMsg = fmt.Sprintf("dns lookup failed: %s", err)
		return result
	}
	if len(ips) == 0 {
		result.ErrorMsg = "dns lookup returned no addresses"
		return result
	}
	ip := ips[0]
	result.Metadata["resolved_ip"] = ip

	// On macOS, use "udp4" for unprivileged ICMP. On Linux, use "ip4:icmp".
	network := "ip4:icmp"
	if runtime.GOOS == "darwin" {
		network = "udp4"
	}

	var totalLatency time.Duration
	successCount := 0

	for i := 0; i < p.packetCount; i++ {
		select {
		case <-ctx.Done():
			result.ErrorMsg = "context cancelled"
			return result
		default:
		}

		latency, pingErr := p.sendPing(ctx, network, ip, timeout, i)
		if pingErr != nil {
			result.Metadata[fmt.Sprintf("ping_%d_error", i)] = pingErr.Error()
			continue
		}
		successCount++
		totalLatency += latency
		result.Metadata[fmt.Sprintf("ping_%d_ms", i)] = fmt.Sprintf("%.2f", float64(latency.Microseconds())/1000.0)
	}

	if successCount == 0 {
		result.ErrorMsg = fmt.Sprintf("all %d pings failed", p.packetCount)
		return result
	}

	avgLatency := totalLatency / time.Duration(successCount)
	result.LatencyMs = float64(avgLatency.Microseconds()) / 1000.0
	result.Success = true
	result.Metadata["packets_sent"] = fmt.Sprintf("%d", p.packetCount)
	result.Metadata["packets_received"] = fmt.Sprintf("%d", successCount)

	return result
}

// sendPing sends a single ICMP echo request and waits for a reply.
func (p *ICMPProber) sendPing(ctx context.Context, network, ip string, timeout time.Duration, seq int) (time.Duration, error) {
	conn, err := icmp.ListenPacket(network, "")
	if err != nil {
		return 0, fmt.Errorf("icmp listen: %w", err)
	}
	defer conn.Close()

	dst := &net.IPAddr{IP: net.ParseIP(ip)}

	// Build ICMP echo request.
	msg := &icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{
			ID:   os.Getpid() & 0xffff,
			Seq:  seq,
			Data: []byte("SAM-PING"),
		},
	}

	msgBytes, err := msg.Marshal(nil)
	if err != nil {
		return 0, fmt.Errorf("marshal icmp: %w", err)
	}

	// Set deadline.
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	conn.SetDeadline(deadline)

	start := time.Now()

	// For macOS (udp4), write to a UDPAddr. For Linux, write to an IPAddr.
	var writeAddr net.Addr
	if network == "udp4" {
		writeAddr = &net.UDPAddr{IP: net.ParseIP(ip)}
	} else {
		writeAddr = dst
	}

	_, err = conn.WriteTo(msgBytes, writeAddr)
	if err != nil {
		return 0, fmt.Errorf("icmp write: %w", err)
	}

	// Read reply.
	reply := make([]byte, 1500)
	n, _, err := conn.ReadFrom(reply)
	if err != nil {
		return 0, fmt.Errorf("icmp read: %w", err)
	}

	latency := time.Since(start)

	// Parse response. Protocol number is always 1 for ICMPv4.
	proto := 1

	parsedMsg, err := icmp.ParseMessage(proto, reply[:n])
	if err != nil {
		return 0, fmt.Errorf("parse icmp reply: %w", err)
	}

	if parsedMsg.Type != ipv4.ICMPTypeEchoReply {
		return 0, fmt.Errorf("unexpected icmp type: %v", parsedMsg.Type)
	}

	return latency, nil
}
