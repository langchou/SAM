package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestUserRole_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		role     domain.UserRole
		expected bool
	}{
		{"admin is valid", domain.UserRoleAdmin, true},
		{"editor is valid", domain.UserRoleEditor, true},
		{"viewer is valid", domain.UserRoleViewer, true},
		{"empty is invalid", domain.UserRole(""), false},
		{"unknown is invalid", domain.UserRole("superadmin"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.role.IsValid())
		})
	}
}

func TestUser_Validate(t *testing.T) {
	validUser := func() *domain.User {
		return &domain.User{
			Email: "test@example.com",
			Name:  "Test User",
			Role:  domain.UserRoleViewer,
		}
	}

	tests := []struct {
		name    string
		modify  func(*domain.User)
		wantErr string
	}{
		{
			name:    "valid user passes",
			modify:  func(u *domain.User) {},
			wantErr: "",
		},
		{
			name:    "empty email fails",
			modify:  func(u *domain.User) { u.Email = "" },
			wantErr: "email is required",
		},
		{
			name:    "invalid email fails",
			modify:  func(u *domain.User) { u.Email = "not-an-email" },
			wantErr: "email format is invalid",
		},
		{
			name:    "empty name fails",
			modify:  func(u *domain.User) { u.Name = "" },
			wantErr: "name is required",
		},
		{
			name:    "name too long fails",
			modify:  func(u *domain.User) { u.Name = string(make([]byte, 256)) },
			wantErr: "name must be 255 characters or fewer",
		},
		{
			name:    "invalid role fails",
			modify:  func(u *domain.User) { u.Role = "superadmin" },
			wantErr: "invalid user role",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := validUser()
			tt.modify(user)
			err := user.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  string
	}{
		{"valid password", "securePassword123", ""},
		{"exactly 8 chars", "12345678", ""},
		{"too short", "short", "password must be at least 8 characters"},
		{"empty password", "", "password must be at least 8 characters"},
		{"too long", string(make([]byte, 129)), "password must be 128 characters or fewer"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := domain.ValidatePassword(tt.password)
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}

func TestTeam_Validate(t *testing.T) {
	tests := []struct {
		name    string
		team    *domain.Team
		wantErr string
	}{
		{
			name:    "valid team",
			team:    &domain.Team{Name: "Engineering"},
			wantErr: "",
		},
		{
			name:    "empty name fails",
			team:    &domain.Team{Name: ""},
			wantErr: "team name is required",
		},
		{
			name:    "name too long fails",
			team:    &domain.Team{Name: string(make([]byte, 256))},
			wantErr: "team name must be 255 characters or fewer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.team.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		})
	}
}
