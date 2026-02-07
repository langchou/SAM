package domain

import "time"

// Target represents a probe target with all configuration needed to execute a probe.
type Target struct {
	Address        string            `json:"address"`
	Port           int               `json:"port,omitempty"`
	Method         string            `json:"method,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Body           string            `json:"body,omitempty"`
	Timeout        time.Duration     `json:"timeout"`
	ExpectedStatus int               `json:"expected_status,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}
