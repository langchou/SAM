//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/domain"
)

func TestServiceLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Clean up any existing test services.
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), "DELETE FROM services WHERE name LIKE 'integration-test-%'")
	})

	// Create a service.
	svc := &domain.Service{
		Name:          "integration-test-service",
		Description:   "Service created by integration test",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
		Tags:          []string{"test", "integration"},
	}

	err := env.serviceRepo.Create(ctx, svc)
	require.NoError(t, err)
	assert.NotEmpty(t, svc.ID, "service ID should be populated after creation")
	assert.False(t, svc.CreatedAt.IsZero(), "created_at should be set")

	// Verify it exists in the database.
	fetched, err := env.serviceRepo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	require.NotNil(t, fetched)
	assert.Equal(t, svc.Name, fetched.Name)
	assert.Equal(t, domain.ProbeTypeHTTP, fetched.ProbeType)
	assert.Equal(t, "https://example.com", fetched.TargetURL)
	assert.Equal(t, []string{"test", "integration"}, fetched.Tags)

	// List services and verify our service is included.
	services, total, err := env.serviceRepo.List(ctx, domain.ServiceFilter{Limit: 100})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 1)

	found := false
	for _, s := range services {
		if s.ID == svc.ID {
			found = true
			break
		}
	}
	assert.True(t, found, "created service should appear in list")

	// Update the service.
	fetched.Name = "integration-test-service-updated"
	fetched.Description = "Updated description"
	err = env.serviceRepo.Update(ctx, fetched)
	require.NoError(t, err)

	updated, err := env.serviceRepo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	assert.Equal(t, "integration-test-service-updated", updated.Name)
	assert.Equal(t, "Updated description", updated.Description)

	// Delete the service.
	err = env.serviceRepo.Delete(ctx, svc.ID)
	require.NoError(t, err)

	// Verify it no longer exists.
	deleted, err := env.serviceRepo.GetByID(ctx, svc.ID)
	require.NoError(t, err)
	assert.Nil(t, deleted, "service should not exist after deletion")
}
