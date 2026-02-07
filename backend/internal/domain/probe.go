package domain

import "time"

// ProbeResult represents the outcome of a single probe execution.
type ProbeResult struct {
	Time       time.Time         `json:"time"`
	ServiceID  string            `json:"service_id"`
	ProbeType  ProbeType         `json:"probe_type"`
	Success    bool              `json:"success"`
	StatusCode int               `json:"status_code,omitempty"`
	LatencyMs  float64           `json:"latency_ms"`
	ErrorMsg   string            `json:"error_msg,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// Heartbeat represents a health report pushed by a monitored service.
type Heartbeat struct {
	Time      time.Time      `json:"time"`
	ServiceID string         `json:"service_id"`
	AgentID   string         `json:"agent_id,omitempty"`
	Status    string         `json:"status"`
	Metrics   map[string]any `json:"metrics,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}
