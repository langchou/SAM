//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api"
	"github.com/jonty/sam/internal/api/handler"
)

func TestAuthFlow(t *testing.T) {
	// Clean up test user after test.
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), "DELETE FROM users WHERE email = 'integration-test@example.com'")
	})

	// Create a test server with real repositories.
	srv := api.NewServer(env.cfg.Server, env.cfg.Auth, env.serviceRepo, env.userRepo, env.logger)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	client := ts.Client()

	// Step 1: Register a new user.
	registerBody := handler.RegisterRequest{
		Email:    "integration-test@example.com",
		Name:     "Integration Test User",
		Password: "SecurePassword123!",
	}
	regJSON, err := json.Marshal(registerBody)
	require.NoError(t, err)

	regResp, err := client.Post(ts.URL+"/api/v1/auth/register", "application/json", bytes.NewReader(regJSON))
	require.NoError(t, err)
	defer regResp.Body.Close()
	assert.Equal(t, http.StatusCreated, regResp.StatusCode)

	var regResult struct {
		Data handler.TokenResponse `json:"data"`
	}
	err = json.NewDecoder(regResp.Body).Decode(&regResult)
	require.NoError(t, err)
	assert.NotEmpty(t, regResult.Data.AccessToken)
	assert.NotEmpty(t, regResult.Data.RefreshToken)

	// Step 2: Login with the same credentials.
	loginBody := handler.LoginRequest{
		Email:    "integration-test@example.com",
		Password: "SecurePassword123!",
	}
	loginJSON, err := json.Marshal(loginBody)
	require.NoError(t, err)

	loginResp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginJSON))
	require.NoError(t, err)
	defer loginResp.Body.Close()
	assert.Equal(t, http.StatusOK, loginResp.StatusCode)

	var loginResult struct {
		Data handler.TokenResponse `json:"data"`
	}
	err = json.NewDecoder(loginResp.Body).Decode(&loginResult)
	require.NoError(t, err)
	accessToken := loginResult.Data.AccessToken
	refreshToken := loginResult.Data.RefreshToken
	assert.NotEmpty(t, accessToken)
	assert.NotEmpty(t, refreshToken)

	// Step 3: Access a protected endpoint using the access token.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/services", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	svcResp, err := client.Do(req)
	require.NoError(t, err)
	defer svcResp.Body.Close()
	_, _ = io.ReadAll(svcResp.Body)
	assert.Equal(t, http.StatusOK, svcResp.StatusCode)

	// Step 4: Refresh the token.
	refreshBody := handler.RefreshRequest{
		RefreshToken: refreshToken,
	}
	refreshJSON, err := json.Marshal(refreshBody)
	require.NoError(t, err)

	refreshResp, err := client.Post(ts.URL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(refreshJSON))
	require.NoError(t, err)
	defer refreshResp.Body.Close()
	assert.Equal(t, http.StatusOK, refreshResp.StatusCode)

	var refreshResult struct {
		Data handler.TokenResponse `json:"data"`
	}
	err = json.NewDecoder(refreshResp.Body).Decode(&refreshResult)
	require.NoError(t, err)
	assert.NotEmpty(t, refreshResult.Data.AccessToken)
	assert.NotEmpty(t, refreshResult.Data.RefreshToken)

	// Step 5: Verify the new access token works.
	req, err = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/services", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+refreshResult.Data.AccessToken)

	verifyResp, err := client.Do(req)
	require.NoError(t, err)
	defer verifyResp.Body.Close()
	_, _ = io.ReadAll(verifyResp.Body)
	assert.Equal(t, http.StatusOK, verifyResp.StatusCode)

	// Step 6: Verify unauthenticated access is rejected.
	req, err = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/services", nil)
	require.NoError(t, err)

	unauthResp, err := client.Do(req)
	require.NoError(t, err)
	defer unauthResp.Body.Close()
	_, _ = io.ReadAll(unauthResp.Body)
	assert.Equal(t, http.StatusUnauthorized, unauthResp.StatusCode)
}
