package handler

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// maxIngestBodySize is the maximum allowed request body size for ingest (1 MB).
const maxIngestBodySize = 1 << 20

// IngestHandler handles the passive data ingestion endpoint.
type IngestHandler struct {
	metricsRepo domain.MetricsRepository
	eventBus    *event.Bus
	apiKey      string
	logger      *slog.Logger
}

// NewIngestHandler creates a new IngestHandler.
func NewIngestHandler(
	metricsRepo domain.MetricsRepository,
	eventBus *event.Bus,
	apiKey string,
	logger *slog.Logger,
) *IngestHandler {
	return &IngestHandler{
		metricsRepo: metricsRepo,
		eventBus:    eventBus,
		apiKey:      apiKey,
		logger:      logger,
	}
}

// IngestRequest represents the request body for the ingest endpoint.
type IngestRequest struct {
	ServiceID string            `json:"service_id"`
	Status    string            `json:"status"`
	LatencyMs float64           `json:"latency_ms"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// Ingest handles POST /api/v1/ingest.
func (h *IngestHandler) Ingest(w http.ResponseWriter, r *http.Request) {
	// Validate API key using constant-time comparison to prevent timing attacks.
	apiKey := r.Header.Get("X-API-Key")
	if apiKey == "" || subtle.ConstantTimeCompare([]byte(apiKey), []byte(h.apiKey)) != 1 {
		JSONError(w, http.StatusUnauthorized, "invalid or missing API key")
		return
	}

	// Limit request body size to prevent abuse.
	r.Body = http.MaxBytesReader(w, r.Body, maxIngestBodySize)

	var req IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.ServiceID == "" {
		JSONError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	if req.Status == "" {
		JSONError(w, http.StatusBadRequest, "status is required")
		return
	}

	// Map the incoming status to a success boolean.
	success := req.Status == string(domain.ServiceStatusUp)

	probeResult := &domain.ProbeResult{
		Time:      time.Now().UTC(),
		ServiceID: req.ServiceID,
		ProbeType: "external",
		Success:   success,
		LatencyMs: req.LatencyMs,
		Metadata:  req.Metadata,
	}

	// Write to metrics repository.
	if err := h.metricsRepo.WriteProbeResult(r.Context(), probeResult); err != nil {
		h.logger.Error("failed to write ingested probe result",
			"error", err,
			"service_id", req.ServiceID,
		)
		JSONError(w, http.StatusInternalServerError, "failed to write metrics")
		return
	}

	// Publish event so StatusTracker and AlertEngine pick it up.
	h.eventBus.Publish(event.Event{
		Type:      event.EventProbeCompleted,
		Timestamp: probeResult.Time,
		Data:      *probeResult,
	})

	// Also publish a metrics.ingested event.
	h.eventBus.Publish(event.Event{
		Type:      event.EventMetricsIngested,
		Timestamp: probeResult.Time,
		Data:      *probeResult,
	})

	h.logger.Info("data ingested",
		"service_id", req.ServiceID,
		"status", req.Status,
		"latency_ms", req.LatencyMs,
	)

	JSON(w, http.StatusAccepted, map[string]string{
		"status":     "accepted",
		"service_id": req.ServiceID,
	})
}
