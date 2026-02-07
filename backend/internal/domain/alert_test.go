package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestAlertRuleType_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		ruleType domain.AlertRuleType
		expected bool
	}{
		{"consecutive_failure is valid", domain.AlertRuleConsecutiveFailure, true},
		{"latency_threshold is valid", domain.AlertRuleLatencyThreshold, true},
		{"sla_breach is valid", domain.AlertRuleSLABreach, true},
		{"empty is invalid", domain.AlertRuleType(""), false},
		{"unknown is invalid", domain.AlertRuleType("custom"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.ruleType.IsValid())
		})
	}
}

func TestAlertRule_Validate(t *testing.T) {
	validRule := func() *domain.AlertRule {
		return &domain.AlertRule{
			ServiceID: "123e4567-e89b-12d3-a456-426614174000",
			Name:      "Test Alert",
			RuleType:  domain.AlertRuleConsecutiveFailure,
			Config:    map[string]any{"threshold": 3},
			Cooldown:  5 * time.Minute,
		}
	}

	tests := []struct {
		name    string
		modify  func(*domain.AlertRule)
		wantErr string
	}{
		{
			name:    "valid rule passes",
			modify:  func(a *domain.AlertRule) {},
			wantErr: "",
		},
		{
			name:    "empty service ID fails",
			modify:  func(a *domain.AlertRule) { a.ServiceID = "" },
			wantErr: "service ID is required",
		},
		{
			name:    "empty name fails",
			modify:  func(a *domain.AlertRule) { a.Name = "" },
			wantErr: "alert rule name is required",
		},
		{
			name:    "name too long fails",
			modify:  func(a *domain.AlertRule) { a.Name = string(make([]byte, 256)) },
			wantErr: "alert rule name must be 255 characters or fewer",
		},
		{
			name:    "invalid rule type fails",
			modify:  func(a *domain.AlertRule) { a.RuleType = "custom" },
			wantErr: "invalid alert rule type",
		},
		{
			name:    "nil config fails",
			modify:  func(a *domain.AlertRule) { a.Config = nil },
			wantErr: "alert rule config is required",
		},
		{
			name:    "negative cooldown fails",
			modify:  func(a *domain.AlertRule) { a.Cooldown = -1 * time.Minute },
			wantErr: "cooldown must not be negative",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := validRule()
			tt.modify(rule)
			err := rule.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}
