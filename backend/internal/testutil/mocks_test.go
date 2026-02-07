package testutil_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/testutil"
)

func TestMockServiceRepository_CRUD(t *testing.T) {
	repo := testutil.NewMockServiceRepository()
	ctx := context.Background()

	// Create.
	svc := &domain.Service{
		Name:          "Test Service",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
	}

	err := repo.Create(ctx, svc)
	require.NoError(t, err)
	assert.NotEmpty(t, svc.ID)

	// GetByID.
	found, err := repo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, svc.Name, found.Name)

	// GetByID - not found.
	notFound, err := repo.GetByID(ctx, "nonexistent")
	require.NoError(t, err)
	assert.Nil(t, notFound)

	// List.
	services, total, err := repo.List(ctx, domain.ServiceFilter{})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Len(t, services, 1)

	// Update.
	svc.Name = "Updated Service"
	err = repo.Update(ctx, svc)
	require.NoError(t, err)

	found, err = repo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated Service", found.Name)

	// Update - not found.
	err = repo.Update(ctx, &domain.Service{ID: "nonexistent"})
	assert.Error(t, err)

	// Delete.
	err = repo.Delete(ctx, svc.ID)
	require.NoError(t, err)

	found, err = repo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	assert.Nil(t, found)

	// Delete - not found.
	err = repo.Delete(ctx, svc.ID)
	assert.Error(t, err)
}

func TestMockServiceRepository_ListWithFilter(t *testing.T) {
	repo := testutil.NewMockServiceRepository()
	ctx := context.Background()

	// Create services in different groups.
	services := []struct {
		name   string
		group  string
		status domain.ServiceStatus
	}{
		{"Service A", "prod", domain.ServiceStatusUp},
		{"Service B", "staging", domain.ServiceStatusDown},
		{"Service C", "prod", domain.ServiceStatusUp},
	}

	for _, s := range services {
		svc := &domain.Service{
			Name:          s.name,
			ProbeType:     domain.ProbeTypeHTTP,
			TargetURL:     "https://example.com",
			ProbeInterval: 30 * time.Second,
			Timeout:       10 * time.Second,
			IsActive:      true,
			CurrentStatus: s.status,
			GroupName:     s.group,
		}
		err := repo.Create(ctx, svc)
		require.NoError(t, err)
	}

	// Filter by group.
	results, total, err := repo.List(ctx, domain.ServiceFilter{GroupName: "prod"})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, results, 2)

	// Filter by status.
	results, total, err = repo.List(ctx, domain.ServiceFilter{Status: domain.ServiceStatusDown})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Len(t, results, 1)

	// Pagination.
	results, total, err = repo.List(ctx, domain.ServiceFilter{Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, results, 1)
}

func TestMockUserRepository_CRUD(t *testing.T) {
	repo := testutil.NewMockUserRepository()
	ctx := context.Background()

	// Create.
	user := &domain.User{
		Email:        "test@example.com",
		Name:         "Test User",
		PasswordHash: "hashed",
		Role:         domain.UserRoleViewer,
	}

	err := repo.Create(ctx, user)
	require.NoError(t, err)
	assert.NotEmpty(t, user.ID)

	// GetByID.
	found, err := repo.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, user.Email, found.Email)

	// GetByEmail.
	found, err = repo.GetByEmail(ctx, "test@example.com")
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, user.ID, found.ID)

	// GetByEmail - not found.
	found, err = repo.GetByEmail(ctx, "nonexistent@example.com")
	require.NoError(t, err)
	assert.Nil(t, found)

	// Duplicate email.
	duplicate := &domain.User{
		Email:        "test@example.com",
		Name:         "Duplicate",
		PasswordHash: "hashed",
		Role:         domain.UserRoleViewer,
	}
	err = repo.Create(ctx, duplicate)
	assert.Error(t, err)

	// Update.
	user.Name = "Updated User"
	err = repo.Update(ctx, user)
	require.NoError(t, err)

	found, err = repo.GetByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated User", found.Name)

	// Delete.
	err = repo.Delete(ctx, user.ID)
	require.NoError(t, err)

	found, err = repo.GetByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Nil(t, found)
}
