package handler

import (
	"net/http"
	"time"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/analytics-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AnalyticsHandler struct {
	svc *service.AnalyticsService
}

func NewAnalyticsHandler(svc *service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)

	r.Route("/analytics", func(r chi.Router) {
		r.Use(middleware.RequireUserID)
		r.Get("/dashboard", h.dashboard)
		r.Get("/cashflow", h.cashflow)
		r.Get("/categories", h.categories)
		r.Get("/accounts/{id}/history", h.accountHistory)
	})

	return r
}

func (h *AnalyticsHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *AnalyticsHandler) dashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}
	currency := r.URL.Query().Get("currency")

	dash, err := h.svc.GetDashboard(r.Context(), userID, currency)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, dash)
}

func (h *AnalyticsHandler) cashflow(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	from, to, ok := h.parseDateRange(w, r)
	if !ok {
		return
	}

	points, err := h.svc.GetCashflow(r.Context(), userID, from, to, r.URL.Query().Get("currency"), r.URL.Query().Get("granularity"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": points})
}

func (h *AnalyticsHandler) categories(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	from, to, ok := h.parseDateRange(w, r)
	if !ok {
		return
	}

	points, err := h.svc.GetCategories(r.Context(), userID, from, to, r.URL.Query().Get("currency"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": points})
}

func (h *AnalyticsHandler) accountHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	accountID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid account id")
		return
	}

	from, to, ok := h.parseDateRange(w, r)
	if !ok {
		return
	}

	points, err := h.svc.GetAccountHistory(r.Context(), userID, accountID, from, to)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": points})
}

func (h *AnalyticsHandler) parseDateRange(w http.ResponseWriter, r *http.Request) (time.Time, time.Time, bool) {
	now := time.Now().UTC()
	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := now

	if fromStr != "" {
		parsed, err := time.Parse("2006-01-02", fromStr)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid from date")
			return time.Time{}, time.Time{}, false
		}
		from = parsed
	}
	if toStr != "" {
		parsed, err := time.Parse("2006-01-02", toStr)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid to date")
			return time.Time{}, time.Time{}, false
		}
		to = parsed
	}
	return from, to, true
}

func (h *AnalyticsHandler) userID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(middleware.GetUserID(r.Context()))
	if err != nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user id")
		return uuid.Nil, false
	}
	return id, true
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	httputil.WriteError(w, status, code, message, middleware.GetRequestID(r.Context()))
}
