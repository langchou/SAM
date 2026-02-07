package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/status"
)

// MetricsHandler handles metrics-related HTTP requests.
type MetricsHandler struct {
	metricsRepo    domain.MetricsRepository
	statusTracker  *status.Tracker
	logger         *slog.Logger
}

// NewMetricsHandler creates a new MetricsHandler.
func NewMetricsHandler(
	metricsRepo domain.MetricsRepository,
	statusTracker *status.Tracker,
	logger *slog.Logger,
) *MetricsHandler {
	return &MetricsHandler{
		metricsRepo:   metricsRepo,
		statusTracker: statusTracker,
		logger:        logger,
	}
}

// GetMetrics handles GET /api/v1/services/{id}/metrics.
// Query params: from, to (RFC3339), granularity (raw, 5m, 1h).
func (h *MetricsHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	if serviceID == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	from, to, err := parseTimeRange(r)
	if err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	granularity := parseGranularity(r.URL.Query().Get("granularity"))

	q := domain.MetricsQuery{
		ServiceID:   serviceID,
		From:        from,
		To:          to,
		Granularity: granularity,
	}

	result, err := h.metricsRepo.Query(r.Context(), q)
	if err != nil {
		h.logger.Error("failed to query metrics", "error", err, "service_id", serviceID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	JSON(w, http.StatusOK, result)
}

// GetUptime handles GET /api/v1/services/{id}/uptime.
// Query params: from, to (RFC3339).
func (h *MetricsHandler) GetUptime(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	if serviceID == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	from, to, err := parseTimeRange(r)
	if err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	q := domain.AggregateQuery{
		ServiceID: serviceID,
		From:      from,
		To:        to,
	}

	agg, err := h.metricsRepo.Aggregate(r.Context(), q)
	if err != nil {
		h.logger.Error("failed to query uptime", "error", err, "service_id", serviceID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	response := map[string]any{
		"service_id":       serviceID,
		"from":             from,
		"to":               to,
		"availability_pct": agg.AvailabilityPct,
		"total_probes":     agg.TotalProbes,
		"success_count":    agg.SuccessCount,
	}

	JSON(w, http.StatusOK, response)
}

// GetLatency handles GET /api/v1/services/{id}/latency.
// Query params: from, to (RFC3339).
func (h *MetricsHandler) GetLatency(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	if serviceID == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	from, to, err := parseTimeRange(r)
	if err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	q := domain.AggregateQuery{
		ServiceID: serviceID,
		From:      from,
		To:        to,
	}

	agg, err := h.metricsRepo.Aggregate(r.Context(), q)
	if err != nil {
		h.logger.Error("failed to query latency", "error", err, "service_id", serviceID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	response := map[string]any{
		"service_id":    serviceID,
		"from":          from,
		"to":            to,
		"avg_latency_ms": agg.AvgLatencyMs,
		"p95_latency_ms": agg.P95LatencyMs,
		"p99_latency_ms": agg.P99LatencyMs,
		"min_latency_ms": agg.MinLatencyMs,
		"max_latency_ms": agg.MaxLatencyMs,
	}

	JSON(w, http.StatusOK, response)
}

// DashboardOverview handles GET /api/v1/dashboard/overview.
// Query params: from, to (RFC3339). Defaults to last 24 hours.
func (h *MetricsHandler) DashboardOverview(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseTimeRange(r)
	if err != nil {
		// Default to last 24 hours.
		to = time.Now()
		from = to.Add(-24 * time.Hour)
	}

	if h.statusTracker == nil {
		JSONError(w, http.StatusInternalServerError, "status tracker not available")
		return
	}

	statuses, err := h.statusTracker.GetAllStatuses(r.Context())
	if err != nil {
		h.logger.Error("failed to get statuses", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Build overview.
	var upCount, downCount, unknownCount int
	serviceStatuses := make([]map[string]any, 0, len(statuses))

	for id, ss := range statuses {
		switch ss.Status {
		case domain.ServiceStatusUp:
			upCount++
		case domain.ServiceStatusDown:
			downCount++
		default:
			unknownCount++
		}

		serviceStatuses = append(serviceStatuses, map[string]any{
			"service_id":           id,
			"status":               string(ss.Status),
			"latency_ms":           ss.LatencyMs,
			"last_check":           ss.LastCheck,
			"consecutive_failures": ss.ConsecutiveFailures,
		})
	}

	response := map[string]any{
		"from":         from,
		"to":           to,
		"total":        len(statuses),
		"up":           upCount,
		"down":         downCount,
		"unknown":      unknownCount,
		"services":     serviceStatuses,
	}

	JSON(w, http.StatusOK, response)
}

// parseTimeRange extracts 'from' and 'to' query parameters as time.Time.
func parseTimeRange(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()

	fromStr := q.Get("from")
	toStr := q.Get("to")

	if fromStr == "" || toStr == "" {
		// Default to last 24 hours.
		to := time.Now()
		from := to.Add(-24 * time.Hour)
		return from, to, nil
	}

	from, err := time.Parse(time.RFC3339, fromStr)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	to, err := time.Parse(time.RFC3339, toStr)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	return from, to, nil
}

// parseGranularity converts a granularity string to a domain.Granularity.
func parseGranularity(s string) domain.Granularity {
	switch s {
	case "5m":
		return domain.Granularity5m
	case "1h":
		return domain.Granularity1h
	default:
		return domain.GranularityRaw
	}
}
