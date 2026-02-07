// Package testutil provides test helpers and mock implementations for testing.
package testutil

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jonty/sam/internal/domain"
)

// MockServiceRepository is an in-memory implementation of domain.ServiceRepository for testing.
type MockServiceRepository struct {
	mu       sync.RWMutex
	services map[string]*domain.Service
}

// NewMockServiceRepository creates a new mock service repository.
func NewMockServiceRepository() *MockServiceRepository {
	return &MockServiceRepository{
		services: make(map[string]*domain.Service),
	}
}

// Create persists a new service in memory.
func (r *MockServiceRepository) Create(_ context.Context, svc *domain.Service) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	svc.ID = uuid.New().String()
	stored := *svc
	r.services[svc.ID] = &stored
	return nil
}

// GetByID retrieves a service by ID from memory.
func (r *MockServiceRepository) GetByID(_ context.Context, id string) (*domain.Service, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	svc, ok := r.services[id]
	if !ok {
		return nil, nil
	}
	copy := *svc
	return &copy, nil
}

// List returns services matching the filter from memory.
func (r *MockServiceRepository) List(_ context.Context, filter domain.ServiceFilter) ([]*domain.Service, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*domain.Service
	for _, svc := range r.services {
		if filter.GroupName != "" && svc.GroupName != filter.GroupName {
			continue
		}
		if filter.Status != "" && svc.CurrentStatus != filter.Status {
			continue
		}
		copy := *svc
		results = append(results, &copy)
	}

	total := len(results)

	// Apply pagination.
	if filter.Offset > 0 && filter.Offset < len(results) {
		results = results[filter.Offset:]
	} else if filter.Offset >= len(results) {
		results = nil
	}
	if filter.Limit > 0 && filter.Limit < len(results) {
		results = results[:filter.Limit]
	}

	return results, total, nil
}

// Update persists changes to a service in memory.
func (r *MockServiceRepository) Update(_ context.Context, svc *domain.Service) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.services[svc.ID]; !ok {
		return fmt.Errorf("service not found: %s", svc.ID)
	}
	stored := *svc
	r.services[svc.ID] = &stored
	return nil
}

// Delete removes a service from memory.
func (r *MockServiceRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.services[id]; !ok {
		return fmt.Errorf("service not found: %s", id)
	}
	delete(r.services, id)
	return nil
}

// MockUserRepository is an in-memory implementation of domain.UserRepository for testing.
type MockUserRepository struct {
	mu    sync.RWMutex
	users map[string]*domain.User
}

// NewMockUserRepository creates a new mock user repository.
func NewMockUserRepository() *MockUserRepository {
	return &MockUserRepository{
		users: make(map[string]*domain.User),
	}
}

// Create persists a new user in memory.
func (r *MockUserRepository) Create(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check for duplicate email.
	for _, u := range r.users {
		if u.Email == user.Email {
			return fmt.Errorf("email already exists: %s", user.Email)
		}
	}

	user.ID = uuid.New().String()
	stored := *user
	r.users[user.ID] = &stored
	return nil
}

// GetByID retrieves a user by ID from memory.
func (r *MockUserRepository) GetByID(_ context.Context, id string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	user, ok := r.users[id]
	if !ok {
		return nil, nil
	}
	copy := *user
	return &copy, nil
}

// GetByEmail retrieves a user by email from memory.
func (r *MockUserRepository) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, user := range r.users {
		if user.Email == email {
			copy := *user
			return &copy, nil
		}
	}
	return nil, nil
}

// List returns all users from memory with pagination.
func (r *MockUserRepository) List(_ context.Context, limit, offset int) ([]*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var users []*domain.User
	for _, user := range r.users {
		copy := *user
		users = append(users, &copy)
	}
	return users, nil
}

// Update persists changes to a user in memory.
func (r *MockUserRepository) Update(_ context.Context, user *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.users[user.ID]; !ok {
		return fmt.Errorf("user not found: %s", user.ID)
	}
	stored := *user
	r.users[user.ID] = &stored
	return nil
}

// Delete removes a user from memory.
func (r *MockUserRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.users[id]; !ok {
		return fmt.Errorf("user not found: %s", id)
	}
	delete(r.users, id)
	return nil
}

// MockAlertRuleRepository is an in-memory implementation of domain.AlertRuleRepository for testing.
type MockAlertRuleRepository struct {
	mu    sync.RWMutex
	rules map[string]*domain.AlertRule
}

// NewMockAlertRuleRepository creates a new mock alert rule repository.
func NewMockAlertRuleRepository() *MockAlertRuleRepository {
	return &MockAlertRuleRepository{
		rules: make(map[string]*domain.AlertRule),
	}
}

// Create persists a new alert rule in memory.
func (r *MockAlertRuleRepository) Create(_ context.Context, rule *domain.AlertRule) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	rule.ID = uuid.New().String()
	now := time.Now().UTC()
	rule.CreatedAt = now
	rule.UpdatedAt = now
	stored := *rule
	r.rules[rule.ID] = &stored
	return nil
}

// GetByID retrieves an alert rule by ID from memory.
func (r *MockAlertRuleRepository) GetByID(_ context.Context, id string) (*domain.AlertRule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	rule, ok := r.rules[id]
	if !ok {
		return nil, nil
	}
	cp := *rule
	return &cp, nil
}

// ListByService returns alert rules for a given service from memory.
func (r *MockAlertRuleRepository) ListByService(_ context.Context, serviceID string) ([]*domain.AlertRule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*domain.AlertRule
	for _, rule := range r.rules {
		if rule.ServiceID == serviceID {
			cp := *rule
			results = append(results, &cp)
		}
	}
	return results, nil
}

// Update persists changes to an alert rule in memory.
func (r *MockAlertRuleRepository) Update(_ context.Context, rule *domain.AlertRule) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.rules[rule.ID]; !ok {
		return fmt.Errorf("alert rule not found: %s", rule.ID)
	}
	rule.UpdatedAt = time.Now().UTC()
	stored := *rule
	r.rules[rule.ID] = &stored
	return nil
}

// Delete removes an alert rule from memory.
func (r *MockAlertRuleRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.rules[id]; !ok {
		return fmt.Errorf("alert rule not found: %s", id)
	}
	delete(r.rules, id)
	return nil
}

// MockIncidentRepository is an in-memory implementation of domain.IncidentRepository for testing.
type MockIncidentRepository struct {
	mu        sync.RWMutex
	incidents map[string]*domain.Incident
}

// NewMockIncidentRepository creates a new mock incident repository.
func NewMockIncidentRepository() *MockIncidentRepository {
	return &MockIncidentRepository{
		incidents: make(map[string]*domain.Incident),
	}
}

// Create persists a new incident in memory.
func (r *MockIncidentRepository) Create(_ context.Context, incident *domain.Incident) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	incident.ID = uuid.New().String()
	now := time.Now().UTC()
	incident.CreatedAt = now
	incident.UpdatedAt = now
	stored := *incident
	r.incidents[incident.ID] = &stored
	return nil
}

// GetByID retrieves an incident by ID from memory.
func (r *MockIncidentRepository) GetByID(_ context.Context, id string) (*domain.Incident, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	incident, ok := r.incidents[id]
	if !ok {
		return nil, nil
	}
	cp := *incident
	return &cp, nil
}

// List returns incidents with optional filtering by status.
func (r *MockIncidentRepository) List(_ context.Context, status domain.IncidentStatus, limit, offset int) ([]*domain.Incident, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*domain.Incident
	for _, incident := range r.incidents {
		if status != "" && incident.Status != status {
			continue
		}
		cp := *incident
		results = append(results, &cp)
	}

	total := len(results)

	if offset > 0 && offset < len(results) {
		results = results[offset:]
	} else if offset >= len(results) {
		results = nil
	}
	if limit > 0 && limit < len(results) {
		results = results[:limit]
	}

	return results, total, nil
}

// ListByService returns incidents for a given service from memory.
func (r *MockIncidentRepository) ListByService(_ context.Context, serviceID string) ([]*domain.Incident, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*domain.Incident
	for _, incident := range r.incidents {
		if incident.ServiceID == serviceID {
			cp := *incident
			results = append(results, &cp)
		}
	}
	return results, nil
}

// Update persists changes to an incident in memory.
func (r *MockIncidentRepository) Update(_ context.Context, incident *domain.Incident) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.incidents[incident.ID]; !ok {
		return fmt.Errorf("incident not found: %s", incident.ID)
	}
	incident.UpdatedAt = time.Now().UTC()
	stored := *incident
	r.incidents[incident.ID] = &stored
	return nil
}
