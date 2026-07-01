package handler

import (
	"encoding/json"
	"net/http"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/services/user-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type InternalHandler struct {
	svc    *service.ProfileService
	secret string
}

func NewInternalHandler(svc *service.ProfileService, secret string) *InternalHandler {
	return &InternalHandler{svc: svc, secret: secret}
}

func (h *InternalHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/profiles", h.createProfile)
	return r
}

type createProfileRequest struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
}

func (h *InternalHandler) createProfile(w http.ResponseWriter, r *http.Request) {
	if h.secret == "" || r.Header.Get("X-Internal-Secret") != h.secret {
		httputil.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized", "")
		return
	}

	var req createProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body", "")
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user_id", "")
		return
	}

	if err := h.svc.CreateDefaultProfile(r.Context(), userID, req.Email); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "INTERNAL", "failed to create profile", "")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}
