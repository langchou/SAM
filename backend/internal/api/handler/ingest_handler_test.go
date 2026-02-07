package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api/handler"
	"github.com/jonty/sam/internal/event"
)

const testIngestAPIKey = "test-api-key-12345"

func newIngestRouter() (*chi.Mux, *mockIngestMetricsRepo, *event.Bus) {
	logger := newTestLogger()
	bus := event.NewBus(64)
	metricsRepo := &mockIngestMetricsRepo{}
	ingestHandler := handler.NewIngestHandler(metricsRepo, bus, testIngestAPIKey, logger)

	r := chi.NewRouter()
	r.Post("/api/v1/ingest", ingestHandler.Ingest)
	return r, metricsRepo, bus
}

func TestIngestHandler_Success(t *testing.T) {
	router, metricsRepo, bus := newIngestRouter()

	// Subscribe to probe.completed to verify event is published.
	probeCh := bus.Subscribe(event.EventProbeCompleted)
	ingestCh := bus.Subscribe(event.EventMetricsIngested)

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		Status:    "up",
		LatencyMs: 42.5,
		Metadata:  map[string]string{"region": "us-east-1"},
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.(map[string]any)
	assert.Equal(t, "accepted", data["status"])
	assert.Equal(t, "svc-123", data["service_id"])

	// Verify metrics repo was called.
	assert.Equal(t, 1, metricsRepo.writeCount())

	// Verify events were published.
	select {
	case evt := <-probeCh:
		assert.Equal(t, event.EventProbeCompleted, evt.Type)
	default:
		t.Fatal("expected probe.completed event")
	}

	select {
	case evt := <-ingestCh:
		assert.Equal(t, event.EventMetricsIngested, evt.Type)
	default:
		t.Fatal("expected metrics.ingested event")
	}

	bus.Close()
}

func TestIngestHandler_DownStatus(t *testing.T) {
	router, metricsRepo, bus := newIngestRouter()
	defer bus.Close()

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		Status:    "down",
		LatencyMs: 0,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Equal(t, 1, metricsRepo.writeCount())

	// The written result should have Success = false.
	results := metricsRepo.getResults()
	require.Len(t, results, 1)
	assert.False(t, results[0].Success)
}

func TestIngestHandler_MissingAPIKey(t *testing.T) {
	router, _, bus := newIngestRouter()
	defer bus.Close()

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		Status:    "up",
		LatencyMs: 10,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// No X-API-Key header.
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	var errResp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "invalid or missing API key")
}

func TestIngestHandler_WrongAPIKey(t *testing.T) {
	router, _, bus := newIngestRouter()
	defer bus.Close()

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		Status:    "up",
		LatencyMs: 10,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "wrong-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestIngestHandler_InvalidBody(t *testing.T) {
	router, _, bus := newIngestRouter()
	defer bus.Close()

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader([]byte("not json")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var errResp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "invalid request body")
}

func TestIngestHandler_MissingServiceID(t *testing.T) {
	router, _, bus := newIngestRouter()
	defer bus.Close()

	body, _ := json.Marshal(handler.IngestRequest{
		Status:    "up",
		LatencyMs: 10,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var errResp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "service_id is required")
}

func TestIngestHandler_MissingStatus(t *testing.T) {
	router, _, bus := newIngestRouter()
	defer bus.Close()

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		LatencyMs: 10,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var errResp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "status is required")
}

func TestIngestHandler_WriteError(t *testing.T) {
	logger := newTestLogger()
	bus := event.NewBus(64)
	defer bus.Close()

	metricsRepo := &mockIngestMetricsRepo{
		forceErr: assert.AnError,
	}
	ingestHandler := handler.NewIngestHandler(metricsRepo, bus, testIngestAPIKey, logger)

	r := chi.NewRouter()
	r.Post("/api/v1/ingest", ingestHandler.Ingest)

	body, _ := json.Marshal(handler.IngestRequest{
		ServiceID: "svc-123",
		Status:    "up",
		LatencyMs: 10,
	})

	req := httptest.NewRequest("POST", "/api/v1/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testIngestAPIKey)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	var errResp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "failed to write metrics")
}
