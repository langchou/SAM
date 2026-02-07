package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestIncidentStatus_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		status   domain.IncidentStatus
		expected bool
	}{
		{"open is valid", domain.IncidentStatusOpen, true},
		{"acknowledged is valid", domain.IncidentStatusAcknowledged, true},
		{"resolved is valid", domain.IncidentStatusResolved, true},
		{"empty is invalid", domain.IncidentStatus(""), false},
		{"unknown is invalid", domain.IncidentStatus("closed"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.status.IsValid())
		})
	}
}

func TestIncidentSeverity_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		severity domain.IncidentSeverity
		expected bool
	}{
		{"critical is valid", domain.IncidentSeverityCritical, true},
		{"warning is valid", domain.IncidentSeverityWarning, true},
		{"info is valid", domain.IncidentSeverityInfo, true},
		{"empty is invalid", domain.IncidentSeverity(""), false},
		{"unknown is invalid", domain.IncidentSeverity("major"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.severity.IsValid())
		})
	}
}

func TestIncident_Validate(t *testing.T) {
	validIncident := func() *domain.Incident {
		return &domain.Incident{
			ServiceID: "123e4567-e89b-12d3-a456-426614174000",
			Title:     "Service is down",
			Status:    domain.IncidentStatusOpen,
			Severity:  domain.IncidentSeverityWarning,
		}
	}

	tests := []struct {
		name    string
		modify  func(*domain.Incident)
		wantErr string
	}{
		{
			name:    "valid incident passes",
			modify:  func(i *domain.Incident) {},
			wantErr: "",
		},
		{
			name:    "empty service ID fails",
			modify:  func(i *domain.Incident) { i.ServiceID = "" },
			wantErr: "service ID is required",
		},
		{
			name:    "empty title fails",
			modify:  func(i *domain.Incident) { i.Title = "" },
			wantErr: "incident title is required",
		},
		{
			name:    "title too long fails",
			modify:  func(i *domain.Incident) { i.Title = string(make([]byte, 501)) },
			wantErr: "incident title must be 500 characters or fewer",
		},
		{
			name:    "invalid status fails",
			modify:  func(i *domain.Incident) { i.Status = "closed" },
			wantErr: "invalid incident status",
		},
		{
			name:    "invalid severity fails",
			modify:  func(i *domain.Incident) { i.Severity = "major" },
			wantErr: "invalid incident severity",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incident := validIncident()
			tt.modify(incident)
			err := incident.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}
