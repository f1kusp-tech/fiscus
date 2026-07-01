package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/services/ledger-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type InternalHandler struct {
	svc    *service.LedgerService
	secret string
}

func NewInternalHandler(svc *service.LedgerService, secret string) *InternalHandler {
	return &InternalHandler{svc: svc, secret: secret}
}

func (h *InternalHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/categories/seed", h.seedCategories)
	return r
}

type seedCategoriesRequest struct {
	UserID string `json:"user_id"`
}

func (h *InternalHandler) seedCategories(w http.ResponseWriter, r *http.Request) {
	if h.secret == "" || r.Header.Get("X-Internal-Secret") != h.secret {
		httputil.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized", "")
		return
	}

	var req seedCategoriesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body", "")
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user_id", "")
		return
	}

	if err := h.svc.SeedDefaultCategories(r.Context(), userID); err != nil {
		slog.Error("seed default categories failed", "user_id", userID, "error", err)
		httputil.WriteError(w, http.StatusInternalServerError, "INTERNAL", "failed to seed categories", "")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}
