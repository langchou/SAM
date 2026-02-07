package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jonty/sam/internal/domain"
)

// IncidentHandler handles incident-related HTTP requests.
type IncidentHandler struct {
	incidentRepo domain.IncidentRepository
	logger       *slog.Logger
}

// NewIncidentHandler creates a new IncidentHandler.
func NewIncidentHandler(incidentRepo domain.IncidentRepository, logger *slog.Logger) *IncidentHandler {
	return &IncidentHandler{
		incidentRepo: incidentRepo,
		logger:       logger,
	}
}

// AddNoteRequest represents the request body for adding a note to an incident.
type AddNoteRequest struct {
	Author  string `json:"author"`
	Content string `json:"content"`
}

// List handles GET /api/v1/incidents.
func (h *IncidentHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}

	var status domain.IncidentStatus
	if s := q.Get("status"); s != "" {
		status = domain.IncidentStatus(s)
	}

	incidents, total, err := h.incidentRepo.List(r.Context(), status, limit, offset)
	if err != nil {
		h.logger.Error("failed to list incidents", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if incidents == nil {
		incidents = []*domain.Incident{}
	}

	JSONPaginated(w, http.StatusOK, incidents, total, limit, offset)
}

// GetByID handles GET /api/v1/incidents/{id}.
func (h *IncidentHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "incident ID is required")
		return
	}

	incident, err := h.incidentRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get incident", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if incident == nil {
		JSONError(w, http.StatusNotFound, "incident not found")
		return
	}

	JSON(w, http.StatusOK, incident)
}

// Acknowledge handles POST /api/v1/incidents/{id}/acknowledge.
func (h *IncidentHandler) Acknowledge(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "incident ID is required")
		return
	}

	incident, err := h.incidentRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get incident for ack", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if incident == nil {
		JSONError(w, http.StatusNotFound, "incident not found")
		return
	}

	if incident.Status != domain.IncidentStatusOpen {
		JSONError(w, http.StatusBadRequest, "only open incidents can be acknowledged")
		return
	}

	now := time.Now().UTC()
	incident.Status = domain.IncidentStatusAcknowledged
	incident.AcknowledgedAt = &now

	if err := h.incidentRepo.Update(r.Context(), incident); err != nil {
		h.logger.Error("failed to acknowledge incident", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("incident acknowledged", "incident_id", id)
	JSON(w, http.StatusOK, incident)
}

// Resolve handles POST /api/v1/incidents/{id}/resolve.
func (h *IncidentHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "incident ID is required")
		return
	}

	incident, err := h.incidentRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get incident for resolve", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if incident == nil {
		JSONError(w, http.StatusNotFound, "incident not found")
		return
	}

	if incident.Status == domain.IncidentStatusResolved {
		JSONError(w, http.StatusBadRequest, "incident is already resolved")
		return
	}

	now := time.Now().UTC()
	incident.Status = domain.IncidentStatusResolved
	incident.ResolvedAt = &now

	if err := h.incidentRepo.Update(r.Context(), incident); err != nil {
		h.logger.Error("failed to resolve incident", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("incident resolved", "incident_id", id)
	JSON(w, http.StatusOK, incident)
}

// AddNote handles POST /api/v1/incidents/{id}/notes.
func (h *IncidentHandler) AddNote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "incident ID is required")
		return
	}

	var req AddNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Content == "" {
		JSONError(w, http.StatusBadRequest, "note content is required")
		return
	}

	incident, err := h.incidentRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get incident for note", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if incident == nil {
		JSONError(w, http.StatusNotFound, "incident not found")
		return
	}

	note := domain.IncidentNote{
		Timestamp: time.Now().UTC(),
		Author:    req.Author,
		Content:   req.Content,
	}

	incident.Notes = append(incident.Notes, note)

	if err := h.incidentRepo.Update(r.Context(), incident); err != nil {
		h.logger.Error("failed to add note to incident", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("note added to incident", "incident_id", id)
	JSON(w, http.StatusOK, incident)
}
