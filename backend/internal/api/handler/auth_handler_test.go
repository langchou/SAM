package handler_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api/handler"
	"github.com/jonty/sam/internal/api/middleware"
	"github.com/jonty/sam/internal/testutil"
)

const testJWTSecret = "test-secret-key-for-testing"

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func newAuthRouter(userRepo *testutil.MockUserRepository) *chi.Mux {
	logger := newTestLogger()
	authHandler := handler.NewAuthHandler(userRepo, testJWTSecret, time.Hour, 7*24*time.Hour, logger)

	r := chi.NewRouter()
	r.Post("/api/v1/auth/register", authHandler.Register)
	r.Post("/api/v1/auth/login", authHandler.Login)
	r.Post("/api/v1/auth/refresh", authHandler.Refresh)
	return r
}

func TestAuthHandler_Register(t *testing.T) {
	tests := []struct {
		name           string
		body           map[string]string
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful registration",
			body: map[string]string{
				"email":    "test@example.com",
				"name":     "Test User",
				"password": "securepassword",
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "invalid JSON body",
			body:           nil,
			expectedStatus: http.StatusBadRequest,
			expectedError:  "invalid request body",
		},
		{
			name: "password too short",
			body: map[string]string{
				"email":    "test@example.com",
				"name":     "Test User",
				"password": "short",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "password must be at least 8 characters",
		},
		{
			name: "invalid email",
			body: map[string]string{
				"email":    "not-an-email",
				"name":     "Test User",
				"password": "securepassword",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "email format is invalid",
		},
		{
			name: "empty name",
			body: map[string]string{
				"email":    "test@example.com",
				"name":     "",
				"password": "securepassword",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "name is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userRepo := testutil.NewMockUserRepository()
			router := newAuthRouter(userRepo)

			var bodyBytes []byte
			if tt.body != nil {
				bodyBytes, _ = json.Marshal(tt.body)
			} else {
				bodyBytes = []byte("invalid json")
			}

			req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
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

				data, ok := resp.Data.(map[string]interface{})
				require.True(t, ok)
				assert.NotEmpty(t, data["access_token"])
				assert.NotEmpty(t, data["refresh_token"])
				assert.Greater(t, data["expires_in"].(float64), float64(0))
			}
		})
	}
}

func TestAuthHandler_Register_DuplicateEmail(t *testing.T) {
	userRepo := testutil.NewMockUserRepository()
	router := newAuthRouter(userRepo)

	body, _ := json.Marshal(map[string]string{
		"email":    "test@example.com",
		"name":     "Test User",
		"password": "securepassword",
	})

	// First registration should succeed.
	req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusCreated, rec.Code)

	// Second registration with same email should fail.
	req = httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestAuthHandler_Login(t *testing.T) {
	userRepo := testutil.NewMockUserRepository()
	router := newAuthRouter(userRepo)

	// Register a user first.
	regBody, _ := json.Marshal(map[string]string{
		"email":    "login@example.com",
		"name":     "Login User",
		"password": "securepassword",
	})
	req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	tests := []struct {
		name           string
		body           map[string]string
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful login",
			body: map[string]string{
				"email":    "login@example.com",
				"password": "securepassword",
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "wrong password",
			body: map[string]string{
				"email":    "login@example.com",
				"password": "wrongpassword",
			},
			expectedStatus: http.StatusUnauthorized,
			expectedError:  "invalid credentials",
		},
		{
			name: "non-existent email",
			body: map[string]string{
				"email":    "nonexistent@example.com",
				"password": "securepassword",
			},
			expectedStatus: http.StatusUnauthorized,
			expectedError:  "invalid credentials",
		},
		{
			name: "empty fields",
			body: map[string]string{
				"email":    "",
				"password": "",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "email and password are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loginBody, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(loginBody))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)

			if tt.expectedError != "" {
				var errResp handler.ErrorResponse
				err := json.NewDecoder(rec.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Contains(t, errResp.Error.Message, tt.expectedError)
			}
		})
	}
}

func TestAuthHandler_Refresh(t *testing.T) {
	userRepo := testutil.NewMockUserRepository()
	router := newAuthRouter(userRepo)

	// Register a user and get tokens.
	regBody, _ := json.Marshal(map[string]string{
		"email":    "refresh@example.com",
		"name":     "Refresh User",
		"password": "securepassword",
	})
	req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var regResp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&regResp)
	require.NoError(t, err)
	data := regResp.Data.(map[string]interface{})
	refreshToken := data["refresh_token"].(string)

	tests := []struct {
		name           string
		body           map[string]string
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful refresh",
			body: map[string]string{
				"refresh_token": refreshToken,
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "invalid refresh token",
			body: map[string]string{
				"refresh_token": "invalid-token",
			},
			expectedStatus: http.StatusUnauthorized,
			expectedError:  "invalid or expired refresh token",
		},
		{
			name: "empty refresh token",
			body: map[string]string{
				"refresh_token": "",
			},
			expectedStatus: http.StatusBadRequest,
			expectedError:  "refresh_token is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refreshBody, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/v1/auth/refresh", bytes.NewReader(refreshBody))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)

			if tt.expectedError != "" {
				var errResp handler.ErrorResponse
				err := json.NewDecoder(rec.Body).Decode(&errResp)
				require.NoError(t, err)
				assert.Contains(t, errResp.Error.Message, tt.expectedError)
			}
		})
	}
}

func TestAuthHandler_Refresh_AccessTokenRejected(t *testing.T) {
	userRepo := testutil.NewMockUserRepository()
	router := newAuthRouter(userRepo)

	// Register to get an access token.
	regBody, _ := json.Marshal(map[string]string{
		"email":    "access@example.com",
		"name":     "Access User",
		"password": "securepassword",
	})
	req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var regResp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&regResp)
	require.NoError(t, err)
	data := regResp.Data.(map[string]interface{})
	accessToken := data["access_token"].(string)

	// Try to use access token as refresh token.
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": accessToken,
	})
	req = httptest.NewRequest("POST", "/api/v1/auth/refresh", bytes.NewReader(refreshBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	var errResp handler.ErrorResponse
	err = json.NewDecoder(rec.Body).Decode(&errResp)
	require.NoError(t, err)
	assert.Contains(t, errResp.Error.Message, "invalid token type")
}

// Helper to get a valid access token for use in authenticated endpoints.
func getValidAccessToken(t *testing.T, userRepo *testutil.MockUserRepository) string {
	t.Helper()
	logger := newTestLogger()
	authHandler := handler.NewAuthHandler(userRepo, testJWTSecret, time.Hour, 7*24*time.Hour, logger)

	r := chi.NewRouter()
	r.Post("/register", authHandler.Register)

	body, _ := json.Marshal(map[string]string{
		"email":    "auth-test@example.com",
		"name":     "Auth Test",
		"password": "securepassword",
	})
	req := httptest.NewRequest("POST", "/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.(map[string]interface{})
	return data["access_token"].(string)
}

// Helper to test that the auth middleware properly rejects unauthenticated requests.
func TestAuthMiddleware_RejectsUnauthenticated(t *testing.T) {
	r := chi.NewRouter()
	r.Use(middleware.Auth(testJWTSecret))
	r.Get("/protected", func(w http.ResponseWriter, r *http.Request) {
		handler.JSON(w, http.StatusOK, map[string]string{"message": "ok"})
	})

	tests := []struct {
		name           string
		authHeader     string
		expectedStatus int
	}{
		{
			name:           "no auth header",
			authHeader:     "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid format",
			authHeader:     "Token invalid",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid bearer token",
			authHeader:     "Bearer invalidtoken",
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/protected", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			assert.Equal(t, tt.expectedStatus, rec.Code)
		})
	}
}

func TestAuthMiddleware_AcceptsValidToken(t *testing.T) {
	userRepo := testutil.NewMockUserRepository()
	token := getValidAccessToken(t, userRepo)

	r := chi.NewRouter()
	r.Use(middleware.Auth(testJWTSecret))
	r.Get("/protected", func(w http.ResponseWriter, r *http.Request) {
		userID := middleware.GetUserID(r.Context())
		role := middleware.GetUserRole(r.Context())
		handler.JSON(w, http.StatusOK, map[string]string{
			"user_id": userID,
			"role":    role,
		})
	})

	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	data := resp.Data.(map[string]interface{})
	assert.NotEmpty(t, data["user_id"])
	assert.Equal(t, "viewer", data["role"])
}
