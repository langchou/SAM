//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api"
	"github.com/jonty/sam/internal/api/handler"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/storage/timescale"
)

func TestIngestPipeline(t *testing.T) {
	// Clean up test data after test.
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = env.pool.Exec(cleanupCtx, "DELETE FROM probe_results WHERE service_id IN (SELECT id FROM services WHERE name LIKE 'integration-ingest-%')")
		_, _ = env.pool.Exec(cleanupCtx, "DELETE FROM services WHERE name LIKE 'integration-ingest-%'")
	})

	// First create a service to reference.
	svc := &domain.Service{
		Name:          "integration-ingest-service",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
	}
	err := env.serviceRepo.Create(t.Context(), svc)
	require.NoError(t, err)

	metricsRepo := timescale.NewMetricsRepository(env.pool)

	// Create a test server with ingest dependencies.
	srv := api.NewServer(env.cfg.Server, env.cfg.Auth, env.serviceRepo, env.userRepo, env.logger, api.ServerDeps{
		MetricsRepo: metricsRepo,
		EventBus:    env.eventBus,
		IngestCfg:   env.cfg.Ingest,
	})
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	client := ts.Client()

	// POST to /api/v1/ingest with a valid API key.
	ingestBody := handler.IngestRequest{
		ServiceID: svc.ID,
		Status:    "up",
		LatencyMs: 42.5,
		Metadata:  map[string]string{"source": "integration-test"},
	}
	bodyJSON, err := json.Marshal(ingestBody)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/ingest", bytes.NewReader(bodyJSON))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", env.cfg.Ingest.APIKey)

	ingestResp, err := client.Do(req)
	require.NoError(t, err)
	defer ingestResp.Body.Close()
	assert.Equal(t, http.StatusAccepted, ingestResp.StatusCode)

	var ingestResult struct {
		Data map[string]string `json:"data"`
	}
	err = json.NewDecoder(ingestResp.Body).Decode(&ingestResult)
	require.NoError(t, err)
	assert.Equal(t, "accepted", ingestResult.Data["status"])
	assert.Equal(t, svc.ID, ingestResult.Data["service_id"])

	// Verify the data was written to the database.
	// Give a small delay for the write to complete.
	time.Sleep(100 * time.Millisecond)

	result, err := metricsRepo.Query(t.Context(), domain.MetricsQuery{
		ServiceID:   svc.ID,
		From:        time.Now().Add(-1 * time.Minute),
		To:          time.Now().Add(1 * time.Minute),
		Granularity: domain.GranularityRaw,
		Limit:       10,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.DataPoints, "should have at least one data point after ingest")

	// Verify ingest without API key is rejected.
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/ingest", bytes.NewReader(bodyJSON))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	unauthResp, err := client.Do(req)
	require.NoError(t, err)
	defer unauthResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, unauthResp.StatusCode)
}
