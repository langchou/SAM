package domain

import "context"

// ServiceRepository defines the storage operations for services.
type ServiceRepository interface {
	// Create persists a new service and populates its ID.
	Create(ctx context.Context, svc *Service) error
	// GetByID retrieves a service by its unique identifier.
	GetByID(ctx context.Context, id string) (*Service, error)
	// List returns services matching the given filter criteria.
	List(ctx context.Context, filter ServiceFilter) ([]*Service, int, error)
	// Update persists changes to an existing service.
	Update(ctx context.Context, svc *Service) error
	// Delete removes a service by its unique identifier.
	Delete(ctx context.Context, id string) error
}

// UserRepository defines the storage operations for users.
type UserRepository interface {
	// Create persists a new user and populates its ID.
	Create(ctx context.Context, user *User) error
	// GetByID retrieves a user by its unique identifier.
	GetByID(ctx context.Context, id string) (*User, error)
	// GetByEmail retrieves a user by their email address.
	GetByEmail(ctx context.Context, email string) (*User, error)
	// List returns all users with optional pagination.
	List(ctx context.Context, limit, offset int) ([]*User, error)
	// Update persists changes to an existing user.
	Update(ctx context.Context, user *User) error
	// Delete removes a user by its unique identifier.
	Delete(ctx context.Context, id string) error
}

// TeamRepository defines the storage operations for teams.
type TeamRepository interface {
	// Create persists a new team and populates its ID.
	Create(ctx context.Context, team *Team) error
	// GetByID retrieves a team by its unique identifier.
	GetByID(ctx context.Context, id string) (*Team, error)
	// List returns all teams.
	List(ctx context.Context) ([]*Team, error)
	// Delete removes a team by its unique identifier.
	Delete(ctx context.Context, id string) error
}

// AlertRuleRepository defines the storage operations for alert rules.
type AlertRuleRepository interface {
	// Create persists a new alert rule and populates its ID.
	Create(ctx context.Context, rule *AlertRule) error
	// GetByID retrieves an alert rule by its unique identifier.
	GetByID(ctx context.Context, id string) (*AlertRule, error)
	// ListByService returns alert rules for a given service.
	ListByService(ctx context.Context, serviceID string) ([]*AlertRule, error)
	// Update persists changes to an existing alert rule.
	Update(ctx context.Context, rule *AlertRule) error
	// Delete removes an alert rule by its unique identifier.
	Delete(ctx context.Context, id string) error
}

// IncidentRepository defines the storage operations for incidents.
type IncidentRepository interface {
	// Create persists a new incident and populates its ID.
	Create(ctx context.Context, incident *Incident) error
	// GetByID retrieves an incident by its unique identifier.
	GetByID(ctx context.Context, id string) (*Incident, error)
	// List returns incidents with optional filtering by status.
	List(ctx context.Context, status IncidentStatus, limit, offset int) ([]*Incident, int, error)
	// ListByService returns incidents for a given service.
	ListByService(ctx context.Context, serviceID string) ([]*Incident, error)
	// Update persists changes to an existing incident.
	Update(ctx context.Context, incident *Incident) error
}
