package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api/handler"
	"github.com/jonty/sam/internal/api/middleware"
	"github.com/jonty/sam/internal/domain"
	"github.com/jonty/sam/internal/testutil"
)

func newAlertRouterWithToken(t *testing.T) (*chi.Mux, string, *testutil.MockAlertRuleRepository) {
	t.Helper()
	alertRuleRepo := testutil.NewMockAlertRuleRepository()
	userRepo := testutil.NewMockUserRepository()
	logger := newTestLogger()

	alertHandler := handler.NewAlertHandler(alertRuleRepo, nil, logger)
	token := getValidAccessToken(t, userRepo)

	r := chi.NewRouter()
	r.Use(middleware.Auth(testJWTSecret))
	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/services/{id}", func(r chi.Router) {
			r.Post("/alerts", alertHandler.Create)
			r.Get("/alerts", alertHandler.ListByService)
		})
		r.Route("/alerts/{alert_id}", func(r chi.Router) {
			r.Get("/", alertHandler.GetByID)
			r.Put("/", alertHandler.Update)
			r.Delete("/", alertHandler.Delete)
		})
	})

	return r, token, alertRuleRepo
}

func TestAlertHandler_Create(t *testing.T) {
	tests := []struct {
		name           string
		body           any
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful creation",
			body: handler.CreateAlertRuleRequest{
				Name:     "High Failure Rate",
				RuleType: domain.AlertRuleConsecutiveFailure,
				Config:   map[string]any{"threshold": 3},
				Cooldown: "5m",
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name: "with notify channels",
			body: handler.CreateAlertRuleRequest{
				Name:     "Latency Alert",
				RuleType: domain.AlertRuleLatencyThreshold,
				Config:   map[string]any{"threshold_ms": 100.0, "count": 3},
				NotifyChannels: []domain.NotifyChannel{
					{Type: "webhook", URL: "https://example.com/hook"},
				},
				Cooldown: "10m",
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name: "missing name",
			body: map[string]any{
				"rule_type": "consecutive_failure",
				"config":    map[string]any{"threshold": 3},
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "alert rule name is required",
		},
		{
			name: "invalid rule type",
			body: map[string]any{
				"name":      "Bad Type",
				"rule_type": "invalid_type",
				"config":    map[string]any{"threshold": 3},
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "invalid alert rule type",
		},
		{
			name: "missing config",
			body: map[string]any{
				"name":      "No Config",
				"rule_type": "consecutive_failure",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "alert rule config is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, token, _ := newAlertRouterWithToken(t)

			bodyBytes, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/v1/services/svc-123/alerts", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)

			if tt.expectedError != "" {
				var errResp handler.ErrorResponse
				err := json.NewDecoder(rec.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Contains(t, errResp.Error.Message, tt.expectedError)
			}

			if tt.expectedStatus == http.StatusCreated {
				var resp handler.Response
				err := json.NewDecoder(rec.Body).Decode(&resp)
				require.NoError(t, err)
				data := resp.Data.(map[string]any)
				assert.NotEmpty(t, data["id"])
				assert.Equal(t, "svc-123", data["service_id"])
			}
		})
	}
}

func TestAlertHandler_ListByService(t *testing.T) {
	router, token, alertRuleRepo := newAlertRouterWithToken(t)

	// Create some rules.
	for _, name := range []string{"Rule A", "Rule B"} {
		rule := &domain.AlertRule{
			ServiceID: "svc-list",
			Name:      name,
			RuleType:  domain.AlertRuleConsecutiveFailure,
			Config:    map[string]any{"threshold": 3},
			IsEnabled: true,
		}
		err := alertRuleRepo.Create(context.Background(), rule)
		require.NoError(t, err)
	}

	// Create rule for different service.
	other := &domain.AlertRule{
		ServiceID: "svc-other",
		Name:      "Other Rule",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}
	err := alertRuleRepo.Create(context.Background(), other)
	require.NoError(t, err)

	req := httptest.NewRequest("GET", "/api/v1/services/svc-list/alerts", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp handler.Response
	err = json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.([]any)
	assert.Len(t, data, 2)
}

func TestAlertHandler_GetByID(t *testing.T) {
	router, token, alertRuleRepo := newAlertRouterWithToken(t)

	rule := &domain.AlertRule{
		ServiceID: "svc-get",
		Name:      "Get Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}
	err := alertRuleRepo.Create(context.Background(), rule)
	require.NoError(t, err)

	t.Run("existing rule", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/alerts/"+rule.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		assert.Equal(t, rule.ID, data["id"])
	})

	t.Run("non-existent rule", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/alerts/nonexistent-id", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestAlertHandler_Update(t *testing.T) {
	router, token, alertRuleRepo := newAlertRouterWithToken(t)

	rule := &domain.AlertRule{
		ServiceID: "svc-upd",
		Name:      "Update Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
		Cooldown:  5 * time.Minute,
	}
	err := alertRuleRepo.Create(context.Background(), rule)
	require.NoError(t, err)

	t.Run("successful update", func(t *testing.T) {
		newName := "Updated Alert"
		isEnabled := false
		body, _ := json.Marshal(handler.UpdateAlertRuleRequest{
			Name:      &newName,
			IsEnabled: &isEnabled,
		})

		req := httptest.NewRequest("PUT", "/api/v1/alerts/"+rule.ID, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		assert.Equal(t, "Updated Alert", data["name"])
		assert.Equal(t, false, data["is_enabled"])
	})

	t.Run("update non-existent rule", func(t *testing.T) {
		newName := "Ghost"
		body, _ := json.Marshal(handler.UpdateAlertRuleRequest{
			Name: &newName,
		})

		req := httptest.NewRequest("PUT", "/api/v1/alerts/nonexistent-id", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestAlertHandler_Delete(t *testing.T) {
	router, token, alertRuleRepo := newAlertRouterWithToken(t)

	rule := &domain.AlertRule{
		ServiceID: "svc-del",
		Name:      "Delete Test",
		RuleType:  domain.AlertRuleConsecutiveFailure,
		Config:    map[string]any{"threshold": 3},
		IsEnabled: true,
	}
	err := alertRuleRepo.Create(context.Background(), rule)
	require.NoError(t, err)

	t.Run("successful delete", func(t *testing.T) {
		req := httptest.NewRequest("DELETE", "/api/v1/alerts/"+rule.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)

		// Verify it's gone.
		req = httptest.NewRequest("GET", "/api/v1/alerts/"+rule.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()

		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("delete non-existent rule", func(t *testing.T) {
		req := httptest.NewRequest("DELETE", "/api/v1/alerts/nonexistent-id", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
