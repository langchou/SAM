package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jonty/sam/internal/api/middleware"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/event"
)

// ServiceHandler handles service-related HTTP requests.
type ServiceHandler struct {
	serviceRepo domain.ServiceRepository
	eventBus    *event.Bus
	logger      *slog.Logger
}

// NewServiceHandler creates a new ServiceHandler.
func NewServiceHandler(serviceRepo domain.ServiceRepository, eventBus *event.Bus, logger *slog.Logger) *ServiceHandler {
	return &ServiceHandler{
		serviceRepo: serviceRepo,
		eventBus:    eventBus,
		logger:      logger,
	}
}

// CreateServiceRequest represents the request body for creating a service.
type CreateServiceRequest struct {
	Name          string             `json:"name"`
	Description   string             `json:"description,omitempty"`
	ProbeType     domain.ProbeType   `json:"probe_type"`
	TargetURL     string             `json:"target_url"`
	ProbeInterval string             `json:"probe_interval"`
	Timeout       string             `json:"timeout"`
	HTTPConfig    *domain.HTTPConfig `json:"http_config,omitempty"`
	GroupName     string             `json:"group_name,omitempty"`
	Tags          []string           `json:"tags,omitempty"`
	TeamID        string             `json:"team_id,omitempty"`
}

// UpdateServiceRequest represents the request body for updating a service.
type UpdateServiceRequest struct {
	Name          *string            `json:"name,omitempty"`
	Description   *string            `json:"description,omitempty"`
	ProbeType     *domain.ProbeType  `json:"probe_type,omitempty"`
	TargetURL     *string            `json:"target_url,omitempty"`
	ProbeInterval *string            `json:"probe_interval,omitempty"`
	Timeout       *string            `json:"timeout,omitempty"`
	HTTPConfig    *domain.HTTPConfig `json:"http_config,omitempty"`
	IsActive      *bool              `json:"is_active,omitempty"`
	GroupName     *string            `json:"group_name,omitempty"`
	Tags          *[]string          `json:"tags,omitempty"`
	TeamID        *string            `json:"team_id,omitempty"`
}

// Create handles POST /api/v1/services.
func (h *ServiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateServiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	probeInterval, err := time.ParseDuration(req.ProbeInterval)
	if err != nil {
		probeInterval = 30 * time.Second
	}

	timeout, err := time.ParseDuration(req.Timeout)
	if err != nil {
		timeout = 10 * time.Second
	}

	svc := &domain.Service{
		Name:          req.Name,
		Description:   req.Description,
		ProbeType:     req.ProbeType,
		TargetURL:     req.TargetURL,
		ProbeInterval: probeInterval,
		Timeout:       timeout,
		HTTPConfig:    req.HTTPConfig,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
		GroupName:     req.GroupName,
		Tags:          req.Tags,
		OwnerID:       middleware.GetUserID(r.Context()),
		TeamID:        req.TeamID,
	}

	if err := svc.Validate(); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.serviceRepo.Create(r.Context(), svc); err != nil {
		h.logger.Error("failed to create service", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("service created", "service_id", svc.ID, "name", svc.Name)
	h.eventBus.Publish(event.Event{
		Type:      event.EventServiceCreated,
		Timestamp: time.Now(),
		Data:      svc,
	})
	JSON(w, http.StatusCreated, svc)
}

// GetByID handles GET /api/v1/services/{id}.
func (h *ServiceHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	svc, err := h.serviceRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get service", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if svc == nil {
		JSONError(w, http.StatusNotFound, "service not found")
		return
	}

	JSON(w, http.StatusOK, svc)
}

// List handles GET /api/v1/services.
func (h *ServiceHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}

	filter := domain.ServiceFilter{
		GroupName: q.Get("group"),
		Limit:    limit,
		Offset:   offset,
	}

	if status := q.Get("status"); status != "" {
		filter.Status = domain.ServiceStatus(status)
	}

	if tags := q.Get("tags"); tags != "" {
		// Simple comma-separated tags.
		filter.Tags = splitTags(tags)
	}

	services, total, err := h.serviceRepo.List(r.Context(), filter)
	if err != nil {
		h.logger.Error("failed to list services", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if services == nil {
		services = []*domain.Service{}
	}

	JSONPaginated(w, http.StatusOK, services, total, limit, offset)
}

// Update handles PUT /api/v1/services/{id}.
func (h *ServiceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	// Fetch existing service.
	svc, err := h.serviceRepo.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get service for update", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if svc == nil {
		JSONError(w, http.StatusNotFound, "service not found")
		return
	}

	var req UpdateServiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Apply partial updates.
	if req.Name != nil {
		svc.Name = *req.Name
	}
	if req.Description != nil {
		svc.Description = *req.Description
	}
	if req.ProbeType != nil {
		svc.ProbeType = *req.ProbeType
	}
	if req.TargetURL != nil {
		svc.TargetURL = *req.TargetURL
	}
	if req.ProbeInterval != nil {
		if d, err := time.ParseDuration(*req.ProbeInterval); err == nil {
			svc.ProbeInterval = d
		}
	}
	if req.Timeout != nil {
		if d, err := time.ParseDuration(*req.Timeout); err == nil {
			svc.Timeout = d
		}
	}
	if req.HTTPConfig != nil {
		svc.HTTPConfig = req.HTTPConfig
	}
	if req.IsActive != nil {
		svc.IsActive = *req.IsActive
	}
	if req.GroupName != nil {
		svc.GroupName = *req.GroupName
	}
	if req.Tags != nil {
		svc.Tags = *req.Tags
	}
	if req.TeamID != nil {
		svc.TeamID = *req.TeamID
	}

	if err := svc.Validate(); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.serviceRepo.Update(r.Context(), svc); err != nil {
		h.logger.Error("failed to update service", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("service updated", "service_id", svc.ID)
	h.eventBus.Publish(event.Event{
		Type:      event.EventServiceUpdated,
		Timestamp: time.Now(),
		Data:      svc,
	})
	JSON(w, http.StatusOK, svc)
}

// Delete handles DELETE /api/v1/services/{id}.
func (h *ServiceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	if err := h.serviceRepo.Delete(r.Context(), id); err != nil {
		h.logger.Error("failed to delete service", "error", err, "id", id)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("service deleted", "service_id", id)
	h.eventBus.Publish(event.Event{
		Type:      event.EventServiceDeleted,
		Timestamp: time.Now(),
		Data:      id,
	})
	w.WriteHeader(http.StatusNoContent)
}

// splitTags splits a comma-separated tag string into a slice.
func splitTags(s string) []string {
	var tags []string
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}
