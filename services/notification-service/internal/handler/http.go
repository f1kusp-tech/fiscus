package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/notification-service/internal/domain"
	"github.com/fiscus/fiscus/services/notification-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type NotificationHandler struct {
	svc *service.NotificationService
}

func NewNotificationHandler(svc *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

func (h *NotificationHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)

	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireUserID)
		r.Get("/notifications", h.list)
		r.Patch("/notifications/{id}/read", h.markRead)
		r.Get("/preferences", h.getPreferences)
		r.Patch("/preferences", h.patchPreferences)
	})

	return r
}

func (h *NotificationHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *NotificationHandler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	items, total, err := h.svc.List(r.Context(), userID, domain.ListFilter{
		Page:  queryInt(r, "page", 1),
		Limit: queryInt(r, "limit", 20),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}

	resp := make([]notificationResponse, 0, len(items))
	for i := range items {
		resp = append(resp, toResponse(&items[i]))
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"items": resp,
		"total": total,
		"page":  queryInt(r, "page", 1),
		"limit": queryInt(r, "limit", 20),
	})
}

func (h *NotificationHandler) markRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid id")
		return
	}

	if err := h.svc.MarkRead(r.Context(), userID, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "NOT_FOUND", "notification not found")
			return
		}
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) getPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}
	prefs, err := h.svc.GetPreferences(r.Context(), userID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toPreferencesResponse(prefs))
}

func (h *NotificationHandler) patchPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var req struct {
		InAppEnabled  *bool `json:"in_app_enabled"`
		EmailEnabled  *bool `json:"email_enabled"`
		BudgetAlerts  *bool `json:"budget_alerts"`
		WeeklySummary *bool `json:"weekly_summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	prefs, err := h.svc.UpdatePreferences(r.Context(), userID, domain.PreferencesUpdate{
		InAppEnabled:  req.InAppEnabled,
		EmailEnabled:  req.EmailEnabled,
		BudgetAlerts:  req.BudgetAlerts,
		WeeklySummary: req.WeeklySummary,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toPreferencesResponse(prefs))
}

type notificationResponse struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	IsRead    bool            `json:"is_read"`
	CreatedAt string          `json:"created_at"`
	ReadAt    *string         `json:"read_at,omitempty"`
}

type preferencesResponse struct {
	InAppEnabled  bool `json:"in_app_enabled"`
	EmailEnabled  bool `json:"email_enabled"`
	BudgetAlerts  bool `json:"budget_alerts"`
	WeeklySummary bool `json:"weekly_summary"`
}

func toResponse(n *domain.Notification) notificationResponse {
	resp := notificationResponse{
		ID:        n.ID.String(),
		Type:      string(n.Type),
		Title:     n.Title,
		Body:      n.Body,
		IsRead:    n.IsRead,
		CreatedAt: n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if len(n.Metadata) > 0 {
		resp.Metadata = n.Metadata
	}
	if n.ReadAt != nil {
		v := n.ReadAt.UTC().Format("2006-01-02T15:04:05Z")
		resp.ReadAt = &v
	}
	return resp
}

func toPreferencesResponse(p *domain.Preferences) preferencesResponse {
	return preferencesResponse{
		InAppEnabled:  p.InAppEnabled,
		EmailEnabled:  p.EmailEnabled,
		BudgetAlerts:  p.BudgetAlerts,
		WeeklySummary: p.WeeklySummary,
	}
}

func (h *NotificationHandler) userID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(middleware.GetUserID(r.Context()))
	if err != nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user id")
		return uuid.Nil, false
	}
	return id, true
}

func queryInt(r *http.Request, key string, fallback int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	httputil.WriteError(w, status, code, message, middleware.GetRequestID(r.Context()))
}
