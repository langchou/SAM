package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jonty/sam/internal/alert"
	"github.com/jonty/sam/internal/domain"
)

// AlertHandler handles alert rule-related HTTP requests.
type AlertHandler struct {
	alertRuleRepo domain.AlertRuleRepository
	alertEngine   *alert.Engine
	logger        *slog.Logger
}

// NewAlertHandler creates a new AlertHandler.
func NewAlertHandler(
	alertRuleRepo domain.AlertRuleRepository,
	alertEngine *alert.Engine,
	logger *slog.Logger,
) *AlertHandler {
	return &AlertHandler{
		alertRuleRepo: alertRuleRepo,
		alertEngine:   alertEngine,
		logger:        logger,
	}
}

// CreateAlertRuleRequest represents the request body for creating an alert rule.
type CreateAlertRuleRequest struct {
	Name           string               `json:"name"`
	RuleType       domain.AlertRuleType `json:"rule_type"`
	Config         map[string]any       `json:"config"`
	NotifyChannels []domain.NotifyChannel `json:"notify_channels,omitempty"`
	Cooldown       string               `json:"cooldown,omitempty"`
	IsEnabled      *bool                `json:"is_enabled,omitempty"`
}

// UpdateAlertRuleRequest represents the request body for updating an alert rule.
type UpdateAlertRuleRequest struct {
	Name           *string                `json:"name,omitempty"`
	RuleType       *domain.AlertRuleType  `json:"rule_type,omitempty"`
	Config         map[string]any         `json:"config,omitempty"`
	NotifyChannels *[]domain.NotifyChannel `json:"notify_channels,omitempty"`
	Cooldown       *string                `json:"cooldown,omitempty"`
	IsEnabled      *bool                  `json:"is_enabled,omitempty"`
}

// Create handles POST /api/v1/services/{id}/alerts.
func (h *AlertHandler) Create(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	if serviceID == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	var req CreateAlertRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	cooldown, err := time.ParseDuration(req.Cooldown)
	if err != nil {
		cooldown = 5 * time.Minute
	}

	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}

	notifyChannels := req.NotifyChannels
	if notifyChannels == nil {
		notifyChannels = []domain.NotifyChannel{}
	}

	rule := &domain.AlertRule{
		ServiceID:      serviceID,
		Name:           req.Name,
		RuleType:       req.RuleType,
		Config:         req.Config,
		NotifyChannels: notifyChannels,
		Cooldown:       cooldown,
		IsEnabled:      isEnabled,
	}

	if err := rule.Validate(); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.alertRuleRepo.Create(r.Context(), rule); err != nil {
		h.logger.Error("failed to create alert rule", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Add to engine for live evaluation.
	if h.alertEngine != nil {
		h.alertEngine.AddRule(rule)
	}

	h.logger.Info("alert rule created", "rule_id", rule.ID, "name", rule.Name)
	JSON(w, http.StatusCreated, rule)
}

// ListByService handles GET /api/v1/services/{id}/alerts.
func (h *AlertHandler) ListByService(w http.ResponseWriter, r *http.Request) {
	serviceID := chi.URLParam(r, "id")
	if serviceID == "" {
		JSONError(w, http.StatusBadRequest, "service ID is required")
		return
	}

	rules, err := h.alertRuleRepo.ListByService(r.Context(), serviceID)
	if err != nil {
		h.logger.Error("failed to list alert rules", "error", err, "service_id", serviceID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if rules == nil {
		rules = []*domain.AlertRule{}
	}

	JSON(w, http.StatusOK, rules)
}

// GetByID handles GET /api/v1/alerts/{alert_id}.
func (h *AlertHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	alertID := chi.URLParam(r, "alert_id")
	if alertID == "" {
		JSONError(w, http.StatusBadRequest, "alert ID is required")
		return
	}

	rule, err := h.alertRuleRepo.GetByID(r.Context(), alertID)
	if err != nil {
		h.logger.Error("failed to get alert rule", "error", err, "id", alertID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if rule == nil {
		JSONError(w, http.StatusNotFound, "alert rule not found")
		return
	}

	JSON(w, http.StatusOK, rule)
}

// Update handles PUT /api/v1/alerts/{alert_id}.
func (h *AlertHandler) Update(w http.ResponseWriter, r *http.Request) {
	alertID := chi.URLParam(r, "alert_id")
	if alertID == "" {
		JSONError(w, http.StatusBadRequest, "alert ID is required")
		return
	}

	rule, err := h.alertRuleRepo.GetByID(r.Context(), alertID)
	if err != nil {
		h.logger.Error("failed to get alert rule for update", "error", err, "id", alertID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if rule == nil {
		JSONError(w, http.StatusNotFound, "alert rule not found")
		return
	}

	var req UpdateAlertRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name != nil {
		rule.Name = *req.Name
	}
	if req.RuleType != nil {
		rule.RuleType = *req.RuleType
	}
	if req.Config != nil {
		rule.Config = req.Config
	}
	if req.NotifyChannels != nil {
		rule.NotifyChannels = *req.NotifyChannels
	}
	if req.Cooldown != nil {
		if d, err := time.ParseDuration(*req.Cooldown); err == nil {
			rule.Cooldown = d
		}
	}
	if req.IsEnabled != nil {
		rule.IsEnabled = *req.IsEnabled
	}

	if err := rule.Validate(); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.alertRuleRepo.Update(r.Context(), rule); err != nil {
		h.logger.Error("failed to update alert rule", "error", err, "id", alertID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Update in engine.
	if h.alertEngine != nil {
		h.alertEngine.UpdateRule(rule)
	}

	h.logger.Info("alert rule updated", "rule_id", rule.ID)
	JSON(w, http.StatusOK, rule)
}

// Delete handles DELETE /api/v1/alerts/{alert_id}.
func (h *AlertHandler) Delete(w http.ResponseWriter, r *http.Request) {
	alertID := chi.URLParam(r, "alert_id")
	if alertID == "" {
		JSONError(w, http.StatusBadRequest, "alert ID is required")
		return
	}

	if err := h.alertRuleRepo.Delete(r.Context(), alertID); err != nil {
		h.logger.Error("failed to delete alert rule", "error", err, "id", alertID)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Remove from engine.
	if h.alertEngine != nil {
		h.alertEngine.RemoveRule(alertID)
	}

	h.logger.Info("alert rule deleted", "rule_id", alertID)
	w.WriteHeader(http.StatusNoContent)
}
