package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/user-service/internal/domain"
	"github.com/fiscus/fiscus/services/user-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ProfileHandler struct {
	svc *service.ProfileService
}

func NewProfileHandler(svc *service.ProfileService) *ProfileHandler {
	return &ProfileHandler{svc: svc}
}

func (h *ProfileHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)
	r.With(middleware.RequireUserID).Get("/me", h.getMe)
	r.With(middleware.RequireUserID).Patch("/me", h.patchMe)
	return r
}

func (h *ProfileHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type profileResponse struct {
	UserID          string  `json:"user_id"`
	DisplayName     *string `json:"display_name"`
	AvatarURL       *string `json:"avatar_url"`
	Timezone        string  `json:"timezone"`
	DefaultCurrency string  `json:"default_currency"`
	Locale          string  `json:"locale"`
}

type updateProfileRequest struct {
	DisplayName     *string `json:"display_name"`
	Timezone        *string `json:"timezone"`
	DefaultCurrency *string `json:"default_currency"`
	Locale          *string `json:"locale"`
}

func (h *ProfileHandler) getMe(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(middleware.GetUserID(r.Context()))
	if err != nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user id")
		return
	}

	profile, err := h.svc.GetProfile(r.Context(), userID)
	if err != nil {
		handleError(w, r, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toResponse(profile))
}

func (h *ProfileHandler) patchMe(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(middleware.GetUserID(r.Context()))
	if err != nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user id")
		return
	}

	var req updateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	profile, err := h.svc.UpdateProfile(r.Context(), userID, domain.ProfileUpdate{
		DisplayName:     req.DisplayName,
		Timezone:        req.Timezone,
		DefaultCurrency: req.DefaultCurrency,
		Locale:          req.Locale,
	})
	if err != nil {
		handleError(w, r, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toResponse(profile))
}

func toResponse(profile *domain.Profile) profileResponse {
	return profileResponse{
		UserID:          profile.UserID.String(),
		DisplayName:     profile.DisplayName,
		AvatarURL:       profile.AvatarURL,
		Timezone:        profile.Timezone,
		DefaultCurrency: profile.DefaultCurrency,
		Locale:          profile.Locale,
	}
}

func handleError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "profile not found")
		return
	}
	if err != nil && err.Error() == "default_currency must be ISO 4217 code" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	httputil.WriteError(w, status, code, message, middleware.GetRequestID(r.Context()))
}
