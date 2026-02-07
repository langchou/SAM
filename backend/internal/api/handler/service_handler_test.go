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
	"github.com/jonty/sam/internal/event"
	"github.com/jonty/sam/internal/testutil"
)

func newServiceRouterWithToken(t *testing.T) (*chi.Mux, string, *testutil.MockServiceRepository) {
	t.Helper()
	serviceRepo := testutil.NewMockServiceRepository()
	userRepo := testutil.NewMockUserRepository()
	logger := newTestLogger()

	serviceHandler := handler.NewServiceHandler(serviceRepo, event.NewBus(64), logger)
	token := getValidAccessToken(t, userRepo)

	r := chi.NewRouter()
	r.Use(middleware.Auth(testJWTSecret))
	r.Route("/api/v1/services", func(r chi.Router) {
		r.Get("/", serviceHandler.List)
		r.Post("/", serviceHandler.Create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", serviceHandler.GetByID)
			r.Put("/", serviceHandler.Update)
			r.Delete("/", serviceHandler.Delete)
		})
	})

	return r, token, serviceRepo
}

func TestServiceHandler_Create(t *testing.T) {
	tests := []struct {
		name           string
		body           interface{}
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful creation",
			body: handler.CreateServiceRequest{
				Name:          "Test Service",
				Description:   "A test service",
				ProbeType:     domain.ProbeTypeHTTP,
				TargetURL:     "https://example.com/health",
				ProbeInterval: "30s",
				Timeout:       "10s",
				GroupName:     "production",
				Tags:          []string{"critical", "api"},
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name: "invalid probe type",
			body: map[string]interface{}{
				"name":           "Test",
				"probe_type":     "grpc",
				"target_url":     "https://example.com",
				"probe_interval": "30s",
				"timeout":        "10s",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "invalid probe type",
		},
		{
			name: "missing name",
			body: map[string]interface{}{
				"probe_type":     "http",
				"target_url":     "https://example.com",
				"probe_interval": "30s",
				"timeout":        "10s",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "service name is required",
		},
		{
			name: "missing target URL",
			body: map[string]interface{}{
				"name":           "Test",
				"probe_type":     "http",
				"probe_interval": "30s",
				"timeout":        "10s",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "target URL is required",
		},
		{
			name: "with HTTP config",
			body: handler.CreateServiceRequest{
				Name:          "HTTP Service",
				ProbeType:     domain.ProbeTypeHTTP,
				TargetURL:     "https://api.example.com/health",
				ProbeInterval: "60s",
				Timeout:       "15s",
				HTTPConfig: &domain.HTTPConfig{
					Method:         "GET",
					ExpectedStatus: 200,
					Headers:        map[string]string{"Authorization": "Bearer test"},
				},
			},
			expectedStatus: http.StatusCreated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, token, _ := newServiceRouterWithToken(t)

			bodyBytes, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/v1/services", bytes.NewReader(bodyBytes))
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
				data := resp.Data.(map[string]interface{})
				assert.NotEmpty(t, data["id"])
				assert.NotEmpty(t, data["name"])
			}
		})
	}
}

func TestServiceHandler_Create_Unauthenticated(t *testing.T) {
	router, _, _ := newServiceRouterWithToken(t)

	body, _ := json.Marshal(handler.CreateServiceRequest{
		Name:          "Test Service",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: "30s",
		Timeout:       "10s",
	})

	req := httptest.NewRequest("POST", "/api/v1/services", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// No Authorization header.
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestServiceHandler_GetByID(t *testing.T) {
	router, token, serviceRepo := newServiceRouterWithToken(t)

	// Create a service first.
	svc := &domain.Service{
		Name:          "Get Test",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
	}
	err := serviceRepo.Create(context.Background(), svc)
	require.NoError(t, err)

	t.Run("existing service", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services/"+svc.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, svc.ID, data["id"])
		assert.Equal(t, "Get Test", data["name"])
	})

	t.Run("non-existent service", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services/nonexistent-id", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestServiceHandler_List(t *testing.T) {
	router, token, serviceRepo := newServiceRouterWithToken(t)

	// Create several services.
	services := []struct {
		name   string
		group  string
		status domain.ServiceStatus
	}{
		{"Service A", "production", domain.ServiceStatusUp},
		{"Service B", "staging", domain.ServiceStatusDown},
		{"Service C", "production", domain.ServiceStatusUp},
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
		err := serviceRepo.Create(context.Background(), svc)
		require.NoError(t, err)
	}

	t.Run("list all services", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]interface{})
		assert.Len(t, data, 3)
		assert.NotNil(t, resp.Meta)
		assert.Equal(t, float64(3), float64(resp.Meta.Total))
	})

	t.Run("filter by group", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services?group=production", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]interface{})
		assert.Len(t, data, 2)
	})

	t.Run("filter by status", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services?status=down", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]interface{})
		assert.Len(t, data, 1)
	})

	t.Run("pagination with limit", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services?limit=2&offset=0", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]interface{})
		assert.LessOrEqual(t, len(data), 2)
		assert.Equal(t, 2, resp.Meta.Limit)
	})

	t.Run("empty result returns empty array", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/services?group=nonexistent", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]interface{})
		assert.Empty(t, data)
	})
}

func TestServiceHandler_Update(t *testing.T) {
	router, token, serviceRepo := newServiceRouterWithToken(t)

	// Create a service to update.
	svc := &domain.Service{
		Name:          "Update Test",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
		GroupName:     "staging",
	}
	err := serviceRepo.Create(context.Background(), svc)
	require.NoError(t, err)

	t.Run("successful update", func(t *testing.T) {
		newName := "Updated Service"
		newGroup := "production"
		body, _ := json.Marshal(handler.UpdateServiceRequest{
			Name:      &newName,
			GroupName: &newGroup,
		})

		req := httptest.NewRequest("PUT", "/api/v1/services/"+svc.ID, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, "Updated Service", data["name"])
		assert.Equal(t, "production", data["group_name"])
	})

	t.Run("update non-existent service", func(t *testing.T) {
		newName := "Ghost"
		body, _ := json.Marshal(handler.UpdateServiceRequest{
			Name: &newName,
		})

		req := httptest.NewRequest("PUT", "/api/v1/services/nonexistent-id", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestServiceHandler_Delete(t *testing.T) {
	router, token, serviceRepo := newServiceRouterWithToken(t)

	// Create a service to delete.
	svc := &domain.Service{
		Name:          "Delete Test",
		ProbeType:     domain.ProbeTypeHTTP,
		TargetURL:     "https://example.com",
		ProbeInterval: 30 * time.Second,
		Timeout:       10 * time.Second,
		IsActive:      true,
		CurrentStatus: domain.ServiceStatusUnknown,
	}
	err := serviceRepo.Create(context.Background(), svc)
	require.NoError(t, err)

	t.Run("successful delete", func(t *testing.T) {
		req := httptest.NewRequest("DELETE", "/api/v1/services/"+svc.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)

		// Verify it's gone.
		req = httptest.NewRequest("GET", "/api/v1/services/"+svc.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("delete non-existent service", func(t *testing.T) {
		req := httptest.NewRequest("DELETE", "/api/v1/services/nonexistent-id", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestHealthCheck(t *testing.T) {
	r := chi.NewRouter()
	r.Get("/health", handler.HealthCheck)

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "ok", data["status"])
}
