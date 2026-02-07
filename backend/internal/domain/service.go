// Package domain contains the core business entities for SAM.
// Domain types are pure Go structs with no external dependencies.
package domain

import (
	"errors"
	"net/url"
	"time"
)

// ProbeType represents the type of probe used to monitor a service.
type ProbeType string

const (
	// ProbeTypeHTTP represents an HTTP/HTTPS probe.
	ProbeTypeHTTP ProbeType = "http"
	// ProbeTypeTCP represents a TCP port probe.
	ProbeTypeTCP ProbeType = "tcp"
	// ProbeTypeICMP represents an ICMP ping probe.
	ProbeTypeICMP ProbeType = "icmp"
	// ProbeTypeDNS represents a DNS resolution probe.
	ProbeTypeDNS ProbeType = "dns"
)

// ValidProbeTypes contains all valid probe type values.
var ValidProbeTypes = []ProbeType{ProbeTypeHTTP, ProbeTypeTCP, ProbeTypeICMP, ProbeTypeDNS}

// IsValid checks whether the probe type is a recognized value.
func (p ProbeType) IsValid() bool {
	for _, v := range ValidProbeTypes {
		if p == v {
			return true
		}
	}
	return false
}

// ServiceStatus represents the current operational status of a service.
type ServiceStatus string

const (
	// ServiceStatusUp indicates the service is responding normally.
	ServiceStatusUp ServiceStatus = "up"
	// ServiceStatusDown indicates the service is not responding.
	ServiceStatusDown ServiceStatus = "down"
	// ServiceStatusDegraded indicates the service is responding but with issues.
	ServiceStatusDegraded ServiceStatus = "degraded"
	// ServiceStatusUnknown indicates the service status has not yet been determined.
	ServiceStatusUnknown ServiceStatus = "unknown"
)

// HTTPConfig holds HTTP-specific probe configuration.
type HTTPConfig struct {
	Method         string            `json:"method,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Body           string            `json:"body,omitempty"`
	ExpectedStatus int               `json:"expected_status,omitempty"`
}

// Service represents a monitored service in the system.
type Service struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Description   string        `json:"description,omitempty"`
	ProbeType     ProbeType     `json:"probe_type"`
	TargetURL     string        `json:"target_url"`
	ProbeInterval time.Duration `json:"probe_interval"`
	Timeout       time.Duration `json:"timeout"`
	HTTPConfig    *HTTPConfig   `json:"http_config,omitempty"`
	IsActive      bool          `json:"is_active"`
	CurrentStatus ServiceStatus `json:"current_status"`
	GroupName     string        `json:"group_name,omitempty"`
	Tags          []string      `json:"tags,omitempty"`
	OwnerID       string        `json:"owner_id,omitempty"`
	TeamID        string        `json:"team_id,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

// ServiceFilter defines filtering and pagination options for listing services.
type ServiceFilter struct {
	GroupName string        `json:"group_name,omitempty"`
	Status    ServiceStatus `json:"status,omitempty"`
	Tags      []string      `json:"tags,omitempty"`
	IsActive  *bool         `json:"is_active,omitempty"`
	TeamID    string        `json:"team_id,omitempty"`
	Limit     int           `json:"limit,omitempty"`
	Offset    int           `json:"offset,omitempty"`
}

// Validate checks the service fields for correctness and returns an error if invalid.
func (s *Service) Validate() error {
	if s.Name == "" {
		return errors.New("service name is required")
	}
	if len(s.Name) > 255 {
		return errors.New("service name must be 255 characters or fewer")
	}
	if !s.ProbeType.IsValid() {
		return errors.New("invalid probe type")
	}
	if s.TargetURL == "" {
		return errors.New("target URL is required")
	}
	if _, err := url.Parse(s.TargetURL); err != nil {
		return errors.New("target URL is not valid")
	}
	if s.ProbeInterval < time.Second {
		return errors.New("probe interval must be at least 1 second")
	}
	if s.Timeout < time.Millisecond*100 {
		return errors.New("timeout must be at least 100 milliseconds")
	}
	if s.Timeout >= s.ProbeInterval {
		return errors.New("timeout must be less than probe interval")
	}
	return nil
}
