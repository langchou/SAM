package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestProbeType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		pt       domain.ProbeType
		expected bool
	}{
		{"http is valid", domain.ProbeTypeHTTP, true},
		{"tcp is valid", domain.ProbeTypeTCP, true},
		{"icmp is valid", domain.ProbeTypeICMP, true},
		{"dns is valid", domain.ProbeTypeDNS, true},
		{"empty is invalid", domain.ProbeType(""), false},
		{"unknown is invalid", domain.ProbeType("grpc"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.pt.IsValid())
		})
	}
}

func TestService_Validate(t *testing.T) {
	validService := func() *domain.Service {
		return &domain.Service{
			Name:          "Test Service",
			ProbeType:     domain.ProbeTypeHTTP,
			TargetURL:     "https://example.com",
			ProbeInterval: 30 * time.Second,
			Timeout:       10 * time.Second,
		}
	}

	tests := []struct {
		name    string
		modify  func(*domain.Service)
		wantErr string
	}{
		{
			name:    "valid service passes",
			modify:  func(s *domain.Service) {},
			wantErr: "",
		},
		{
			name:    "empty name fails",
			modify:  func(s *domain.Service) { s.Name = "" },
			wantErr: "service name is required",
		},
		{
			name:    "name too long fails",
			modify:  func(s *domain.Service) { s.Name = string(make([]byte, 256)) },
			wantErr: "service name must be 255 characters or fewer",
		},
		{
			name:    "invalid probe type fails",
			modify:  func(s *domain.Service) { s.ProbeType = "grpc" },
			wantErr: "invalid probe type",
		},
		{
			name:    "empty target URL fails",
			modify:  func(s *domain.Service) { s.TargetURL = "" },
			wantErr: "target URL is required",
		},
		{
			name:    "probe interval too short fails",
			modify:  func(s *domain.Service) { s.ProbeInterval = 500 * time.Millisecond },
			wantErr: "probe interval must be at least 1 second",
		},
		{
			name:    "timeout too short fails",
			modify:  func(s *domain.Service) { s.Timeout = 50 * time.Millisecond },
			wantErr: "timeout must be at least 100 milliseconds",
		},
		{
			name: "timeout >= interval fails",
			modify: func(s *domain.Service) {
				s.ProbeInterval = 10 * time.Second
				s.Timeout = 10 * time.Second
			},
			wantErr: "timeout must be less than probe interval",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := validService()
			tt.modify(svc)
			err := svc.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}

func TestServiceStatus_Values(t *testing.T) {
	assert.Equal(t, domain.ServiceStatus("up"), domain.ServiceStatusUp)
	assert.Equal(t, domain.ServiceStatus("down"), domain.ServiceStatusDown)
	assert.Equal(t, domain.ServiceStatus("degraded"), domain.ServiceStatusDegraded)
	assert.Equal(t, domain.ServiceStatus("unknown"), domain.ServiceStatusUnknown)
}
