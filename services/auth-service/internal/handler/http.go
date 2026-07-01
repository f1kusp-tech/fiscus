package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/auth-service/internal/domain"
	"github.com/fiscus/fiscus/services/auth-service/internal/service"
	"github.com/go-chi/chi/v5"
)

type AuthHandler struct {
	svc *service.AuthService
}

func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)
	r.Post("/register", h.register)
	r.Post("/login", h.login)
	r.Post("/refresh", h.refresh)
	r.Post("/logout", h.logout)
	r.Get("/introspect", h.introspect)
	return r
}

func (h *AuthHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

func (h *AuthHandler) register(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAuthError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	pair, err := h.svc.Register(r.Context(), req.Email, req.Password)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeTokenResponse(w, pair)
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAuthError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	pair, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeTokenResponse(w, pair)
}

func (h *AuthHandler) refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAuthError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	pair, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	writeTokenResponse(w, pair)
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	access := extractBearer(r.Header.Get("Authorization"))
	if err := h.svc.Logout(r.Context(), access, req.RefreshToken); err != nil {
		handleServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) introspect(w http.ResponseWriter, r *http.Request) {
	token := extractBearer(r.Header.Get("Authorization"))
	if token == "" {
		writeAuthError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "missing token")
		return
	}

	userID, email, err := h.svc.Introspect(r.Context(), token)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"user_id": userID.String(),
		"email":   email,
	})
}

func writeTokenResponse(w http.ResponseWriter, pair domain.TokenPair) {
	httputil.WriteJSON(w, http.StatusOK, tokenResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresIn,
		TokenType:    "Bearer",
	})
}

func extractBearer(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return parts[1]
}

func handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	requestID := middleware.GetRequestID(r.Context())

	switch {
	case errors.Is(err, domain.ErrEmailTaken):
		writeAuthError(w, r, http.StatusConflict, "CONFLICT", "email already registered", requestID)
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeAuthError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid email or password", requestID)
	case errors.Is(err, domain.ErrInvalidToken), errors.Is(err, domain.ErrTokenRevoked):
		writeAuthError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error(), requestID)
	case strings.Contains(err.Error(), "too many login"):
		writeAuthError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", err.Error(), requestID)
	case strings.Contains(err.Error(), "create profile:"):
		writeAuthError(w, r, http.StatusServiceUnavailable, "PROVISIONING_FAILED", "account setup failed, please try again", requestID)
	default:
		if isValidationError(err) {
			writeAuthError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), requestID)
			return
		}
		writeAuthError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error", requestID)
	}
}

func isValidationError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "email") || strings.Contains(msg, "password")
}

func writeAuthError(w http.ResponseWriter, r *http.Request, status int, code, message string, requestID ...string) {
	id := middleware.GetRequestID(r.Context())
	if len(requestID) > 0 && requestID[0] != "" {
		id = requestID[0]
	}
	httputil.WriteError(w, status, code, message, id)
}
