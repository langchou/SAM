package domain

import (
	"errors"
	"net/mail"
	"time"
)

// UserRole represents the authorization level of a user.
type UserRole string

const (
	// UserRoleAdmin grants full administrative access.
	UserRoleAdmin UserRole = "admin"
	// UserRoleEditor grants read-write access to services and alerts.
	UserRoleEditor UserRole = "editor"
	// UserRoleViewer grants read-only access.
	UserRoleViewer UserRole = "viewer"
)

// ValidUserRoles contains all valid user role values.
var ValidUserRoles = []UserRole{UserRoleAdmin, UserRoleEditor, UserRoleViewer}

// IsValid checks whether the user role is a recognized value.
func (r UserRole) IsValid() bool {
	for _, v := range ValidUserRoles {
		if r == v {
			return true
		}
	}
	return false
}

// User represents a registered user in the system.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	Role         UserRole  `json:"role"`
	TeamID       string    `json:"team_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Team represents a group of users who manage services together.
type Team struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Validate checks user fields for correctness and returns an error if invalid.
func (u *User) Validate() error {
	if u.Email == "" {
		return errors.New("email is required")
	}
	if _, err := mail.ParseAddress(u.Email); err != nil {
		return errors.New("email format is invalid")
	}
	if u.Name == "" {
		return errors.New("name is required")
	}
	if len(u.Name) > 255 {
		return errors.New("name must be 255 characters or fewer")
	}
	if !u.Role.IsValid() {
		return errors.New("invalid user role")
	}
	return nil
}

// ValidatePassword checks that a plaintext password meets minimum requirements.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(password) > 128 {
		return errors.New("password must be 128 characters or fewer")
	}
	return nil
}

// Validate checks team fields for correctness and returns an error if invalid.
func (t *Team) Validate() error {
	if t.Name == "" {
		return errors.New("team name is required")
	}
	if len(t.Name) > 255 {
		return errors.New("team name must be 255 characters or fewer")
	}
	return nil
}
