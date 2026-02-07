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

func newIncidentRouterWithToken(t *testing.T) (*chi.Mux, string, *testutil.MockIncidentRepository) {
	t.Helper()
	incidentRepo := testutil.NewMockIncidentRepository()
	userRepo := testutil.NewMockUserRepository()
	logger := newTestLogger()

	incidentHandler := handler.NewIncidentHandler(incidentRepo, logger)
	token := getValidAccessToken(t, userRepo)

	r := chi.NewRouter()
	r.Use(middleware.Auth(testJWTSecret))
	r.Route("/api/v1/incidents", func(r chi.Router) {
		r.Get("/", incidentHandler.List)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", incidentHandler.GetByID)
			r.Post("/acknowledge", incidentHandler.Acknowledge)
			r.Post("/resolve", incidentHandler.Resolve)
			r.Post("/notes", incidentHandler.AddNote)
		})
	})

	return r, token, incidentRepo
}

func createTestIncident(t *testing.T, repo *testutil.MockIncidentRepository, serviceID, title string, status domain.IncidentStatus) *domain.Incident {
	t.Helper()
	incident := &domain.Incident{
		ServiceID: serviceID,
		Title:     title,
		Status:    status,
		Severity:  domain.IncidentSeverityWarning,
		StartedAt: time.Now().UTC(),
		Notes:     []domain.IncidentNote{},
	}
	err := repo.Create(context.Background(), incident)
	require.NoError(t, err)
	return incident
}

func TestIncidentHandler_List(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	createTestIncident(t, incidentRepo, "svc-1", "Incident A", domain.IncidentStatusOpen)
	createTestIncident(t, incidentRepo, "svc-1", "Incident B", domain.IncidentStatusAcknowledged)
	createTestIncident(t, incidentRepo, "svc-2", "Incident C", domain.IncidentStatusResolved)

	t.Run("list all incidents", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/incidents", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]any)
		assert.Len(t, data, 3)
		assert.NotNil(t, resp.Meta)
		assert.Equal(t, 3, resp.Meta.Total)
	})

	t.Run("filter by status", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/incidents?status=open", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]any)
		assert.Len(t, data, 1)
	})

	t.Run("pagination", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/incidents?limit=2&offset=0", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.([]any)
		assert.LessOrEqual(t, len(data), 2)
		assert.Equal(t, 2, resp.Meta.Limit)
	})
}

func TestIncidentHandler_GetByID(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	incident := createTestIncident(t, incidentRepo, "svc-1", "Get Test", domain.IncidentStatusOpen)

	t.Run("existing incident", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/incidents/"+incident.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		assert.Equal(t, incident.ID, data["id"])
		assert.Equal(t, "Get Test", data["title"])
	})

	t.Run("non-existent incident", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/incidents/nonexistent-id", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestIncidentHandler_Acknowledge(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	t.Run("acknowledge open incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Ack Test", domain.IncidentStatusOpen)

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/acknowledge", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		assert.Equal(t, "acknowledged", data["status"])
		assert.NotNil(t, data["acknowledged_at"])
	})

	t.Run("acknowledge non-open incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Already Acked", domain.IncidentStatusAcknowledged)

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/acknowledge", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)

		var errResp handler.ErrorResponse
		err := json.NewDecoder(rec.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Contains(t, errResp.Error.Message, "only open incidents")
	})

	t.Run("acknowledge non-existent incident", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/incidents/nonexistent-id/acknowledge", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestIncidentHandler_Resolve(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	t.Run("resolve open incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Resolve Test", domain.IncidentStatusOpen)

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/resolve", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		assert.Equal(t, "resolved", data["status"])
		assert.NotNil(t, data["resolved_at"])
	})

	t.Run("resolve acknowledged incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Resolve Acked", domain.IncidentStatusAcknowledged)

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/resolve", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("resolve already resolved incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Already Resolved", domain.IncidentStatusResolved)

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/resolve", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)

		var errResp handler.ErrorResponse
		err := json.NewDecoder(rec.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Contains(t, errResp.Error.Message, "already resolved")
	})
}

func TestIncidentHandler_AddNote(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	t.Run("add note to incident", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Note Test", domain.IncidentStatusOpen)

		body, _ := json.Marshal(handler.AddNoteRequest{
			Author:  "test-user",
			Content: "Investigating the issue",
		})

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/notes", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		notes := data["notes"].([]any)
		assert.Len(t, notes, 1)
		note := notes[0].(map[string]any)
		assert.Equal(t, "test-user", note["author"])
		assert.Equal(t, "Investigating the issue", note["content"])
	})

	t.Run("add multiple notes", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Multi Note", domain.IncidentStatusOpen)

		for _, content := range []string{"First note", "Second note"} {
			body, _ := json.Marshal(handler.AddNoteRequest{
				Author:  "test-user",
				Content: content,
			})

			req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/notes", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}

		// Verify both notes are present.
		req := httptest.NewRequest("GET", "/api/v1/incidents/"+incident.ID, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp handler.Response
		err := json.NewDecoder(rec.Body).Decode(&resp)
		require.NoError(t, err)
		data := resp.Data.(map[string]any)
		notes := data["notes"].([]any)
		assert.Len(t, notes, 2)
	})

	t.Run("add note with empty content", func(t *testing.T) {
		incident := createTestIncident(t, incidentRepo, "svc-1", "Empty Note", domain.IncidentStatusOpen)

		body, _ := json.Marshal(handler.AddNoteRequest{
			Author:  "test-user",
			Content: "",
		})

		req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/notes", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("add note to non-existent incident", func(t *testing.T) {
		body, _ := json.Marshal(handler.AddNoteRequest{
			Author:  "test-user",
			Content: "Note for nothing",
		})

		req := httptest.NewRequest("POST", "/api/v1/incidents/nonexistent-id/notes", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestIncidentHandler_FullLifecycle(t *testing.T) {
	router, token, incidentRepo := newIncidentRouterWithToken(t)

	// Create incident.
	incident := createTestIncident(t, incidentRepo, "svc-lifecycle", "Lifecycle Test", domain.IncidentStatusOpen)

	// Step 1: Add a note.
	body, _ := json.Marshal(handler.AddNoteRequest{
		Author:  "on-call",
		Content: "Looking into it",
	})
	req := httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/notes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Step 2: Acknowledge.
	req = httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/acknowledge", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Step 3: Add another note.
	body, _ = json.Marshal(handler.AddNoteRequest{
		Author:  "on-call",
		Content: "Root cause found",
	})
	req = httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/notes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Step 4: Resolve.
	req = httptest.NewRequest("POST", "/api/v1/incidents/"+incident.ID+"/resolve", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Step 5: Verify final state.
	req = httptest.NewRequest("GET", "/api/v1/incidents/"+incident.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.(map[string]any)
	assert.Equal(t, "resolved", data["status"])
	assert.NotNil(t, data["acknowledged_at"])
	assert.NotNil(t, data["resolved_at"])
	notes := data["notes"].([]any)
	assert.Len(t, notes, 2)
}
