package handler

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/jonty/sam/internal/domain"
)

// AuthHandler handles authentication-related HTTP requests.
type AuthHandler struct {
	userRepo       domain.UserRepository
	jwtSecret      string
	tokenExpiry    time.Duration
	refreshExpiry  time.Duration
	logger         *slog.Logger
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(
	userRepo domain.UserRepository,
	jwtSecret string,
	tokenExpiry time.Duration,
	refreshExpiry time.Duration,
	logger *slog.Logger,
) *AuthHandler {
	return &AuthHandler{
		userRepo:      userRepo,
		jwtSecret:     jwtSecret,
		tokenExpiry:   tokenExpiry,
		refreshExpiry: refreshExpiry,
		logger:        logger,
	}
}

// RegisterRequest represents the request body for user registration.
type RegisterRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

// LoginRequest represents the request body for user login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// RefreshRequest represents the request body for token refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// TokenResponse represents the response containing auth tokens.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Register handles POST /api/v1/auth/register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate password.
	if err := domain.ValidatePassword(req.Password); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Check for existing user.
	existing, err := h.userRepo.GetByEmail(r.Context(), req.Email)
	if err != nil {
		h.logger.Error("failed to check existing user", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if existing != nil {
		JSONError(w, http.StatusConflict, "email already registered")
		return
	}

	// Hash password.
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("failed to hash password", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	user := &domain.User{
		Email:        req.Email,
		Name:         req.Name,
		PasswordHash: string(hashedPassword),
		Role:         domain.UserRoleViewer,
	}

	if err := user.Validate(); err != nil {
		JSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.userRepo.Create(r.Context(), user); err != nil {
		h.logger.Error("failed to create user", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Generate tokens.
	tokenResp, err := h.generateTokens(user)
	if err != nil {
		h.logger.Error("failed to generate tokens", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("user registered", "user_id", user.ID, "email", user.Email)
	JSON(w, http.StatusCreated, tokenResp)
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Email == "" || req.Password == "" {
		JSONError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	user, err := h.userRepo.GetByEmail(r.Context(), req.Email)
	if err != nil {
		h.logger.Error("failed to get user", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if user == nil {
		JSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		JSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	tokenResp, err := h.generateTokens(user)
	if err != nil {
		h.logger.Error("failed to generate tokens", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("user logged in", "user_id", user.ID, "email", user.Email)
	JSON(w, http.StatusOK, tokenResp)
}

// Refresh handles POST /api/v1/auth/refresh.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.RefreshToken == "" {
		JSONError(w, http.StatusBadRequest, "refresh_token is required")
		return
	}

	// Validate refresh token.
	token, err := jwt.Parse(req.RefreshToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(h.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		JSONError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		JSONError(w, http.StatusUnauthorized, "invalid token claims")
		return
	}

	// Verify this is a refresh token.
	tokenType, ok := claims["type"].(string)
	if !ok || tokenType != "refresh" {
		JSONError(w, http.StatusUnauthorized, "invalid token type")
		return
	}

	userID, ok := claims["sub"].(string)
	if !ok || userID == "" {
		JSONError(w, http.StatusUnauthorized, "invalid token subject")
		return
	}

	// Look up the user to make sure they still exist.
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		h.logger.Error("failed to get user for refresh", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if user == nil {
		JSONError(w, http.StatusUnauthorized, "user not found")
		return
	}

	tokenResp, err := h.generateTokens(user)
	if err != nil {
		h.logger.Error("failed to generate tokens", "error", err)
		JSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	h.logger.Info("token refreshed", "user_id", user.ID)
	JSON(w, http.StatusOK, tokenResp)
}

// generateTokens creates an access token and refresh token for the given user.
func (h *AuthHandler) generateTokens(user *domain.User) (*TokenResponse, error) {
	now := time.Now()

	// Access token.
	accessClaims := jwt.MapClaims{
		"sub":  user.ID,
		"email": user.Email,
		"role": string(user.Role),
		"type": "access",
		"iat":  now.Unix(),
		"exp":  now.Add(h.tokenExpiry).Unix(),
	}
	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessString, err := accessToken.SignedString([]byte(h.jwtSecret))
	if err != nil {
		return nil, fmt.Errorf("signing access token: %w", err)
	}

	// Refresh token.
	refreshClaims := jwt.MapClaims{
		"sub":  user.ID,
		"type": "refresh",
		"iat":  now.Unix(),
		"exp":  now.Add(h.refreshExpiry).Unix(),
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshString, err := refreshToken.SignedString([]byte(h.jwtSecret))
	if err != nil {
		return nil, fmt.Errorf("signing refresh token: %w", err)
	}

	return &TokenResponse{
		AccessToken:  accessString,
		RefreshToken: refreshString,
		ExpiresIn:    int64(h.tokenExpiry.Seconds()),
	}, nil
}
