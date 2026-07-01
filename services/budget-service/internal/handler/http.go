package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/fiscus/fiscus/services/budget-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type BudgetHandler struct {
	svc *service.BudgetService
}

func NewBudgetHandler(svc *service.BudgetService) *BudgetHandler {
	return &BudgetHandler{svc: svc}
}

func (h *BudgetHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)

	r.Route("/budgets", func(r chi.Router) {
		r.Use(middleware.RequireUserID)
		r.Get("/", h.listBudgets)
		r.Post("/", h.createBudget)
		r.Get("/{id}", h.getBudget)
		r.Patch("/{id}", h.updateBudget)
		r.Delete("/{id}", h.deleteBudget)
		r.Get("/{id}/periods", h.listPeriods)
		r.Get("/{id}/current", h.getCurrent)
	})

	r.Route("/goals", func(r chi.Router) {
		r.Use(middleware.RequireUserID)
		r.Get("/", h.listGoals)
		r.Post("/", h.createGoal)
		r.Get("/{id}", h.getGoal)
		r.Patch("/{id}", h.updateGoal)
		r.Delete("/{id}", h.deleteGoal)
		r.Get("/{id}/current", h.getGoalCurrent)
	})

	return r
}

func (h *BudgetHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *BudgetHandler) createBudget(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		CategoryID            string `json:"category_id"`
		Name                  string `json:"name"`
		AmountLimit           int64  `json:"amount_limit"`
		Currency              string `json:"currency"`
		PeriodType            string `json:"period_type"`
		StartDate             string `json:"start_date"`
		AlertThresholdPercent int    `json:"alert_threshold_percent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	categoryID, err := uuid.Parse(req.CategoryID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid category_id")
		return
	}

	var startDate time.Time
	if req.StartDate != "" {
		startDate, err = time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid start_date")
			return
		}
	}

	periodType := domain.PeriodMonthly
	if req.PeriodType != "" {
		periodType = domain.PeriodType(req.PeriodType)
	}

	budget, err := h.svc.CreateBudget(r.Context(), userID, domain.CreateBudgetInput{
		CategoryID:            categoryID,
		Name:                  req.Name,
		AmountLimit:           req.AmountLimit,
		Currency:              req.Currency,
		PeriodType:            periodType,
		StartDate:             startDate,
		AlertThresholdPercent: req.AlertThresholdPercent,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toBudgetResponse(budget))
}

func (h *BudgetHandler) listBudgets(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgets, err := h.svc.ListBudgets(r.Context(), userID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	items := make([]budgetResponse, 0, len(budgets))
	for i := range budgets {
		items = append(items, toBudgetResponse(&budgets[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *BudgetHandler) getBudget(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgetID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	budget, err := h.svc.GetBudget(r.Context(), userID, budgetID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toBudgetResponse(budget))
}

func (h *BudgetHandler) updateBudget(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgetID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req struct {
		Name                  *string `json:"name"`
		AmountLimit           *int64  `json:"amount_limit"`
		AlertThresholdPercent *int    `json:"alert_threshold_percent"`
		IsActive              *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	budget, err := h.svc.UpdateBudget(r.Context(), userID, budgetID, domain.UpdateBudgetInput{
		Name:                  req.Name,
		AmountLimit:           req.AmountLimit,
		AlertThresholdPercent: req.AlertThresholdPercent,
		IsActive:              req.IsActive,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toBudgetResponse(budget))
}

func (h *BudgetHandler) deleteBudget(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgetID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.svc.DeleteBudget(r.Context(), userID, budgetID); err != nil {
		handleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BudgetHandler) listPeriods(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgetID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	periods, err := h.svc.ListPeriods(r.Context(), userID, budgetID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	items := make([]periodResponse, 0, len(periods))
	for i := range periods {
		items = append(items, toPeriodResponse(&periods[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *BudgetHandler) getCurrent(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	budgetID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	view, err := h.svc.GetCurrent(r.Context(), userID, budgetID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, currentBudgetResponse{
		Budget:    toBudgetResponse(&view.Budget),
		Period:    toPeriodResponse(&view.Period),
		Remaining: view.Remaining,
	})
}

func (h *BudgetHandler) createGoal(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		AccountID             string  `json:"account_id"`
		Name                  string  `json:"name"`
		TargetAmount          int64   `json:"target_amount"`
		InitialSavedAmount    int64   `json:"initial_saved_amount"`
		Currency              string  `json:"currency"`
		StartDate             string  `json:"start_date"`
		Deadline              *string `json:"deadline"`
		AlertThresholdPercent int     `json:"alert_threshold_percent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	accountID, err := uuid.Parse(req.AccountID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid account_id")
		return
	}

	var startDate time.Time
	if req.StartDate != "" {
		startDate, err = time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid start_date")
			return
		}
	}

	var deadline *time.Time
	if req.Deadline != nil && *req.Deadline != "" {
		d, err := time.Parse("2006-01-02", *req.Deadline)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid deadline")
			return
		}
		deadline = &d
	}

	goal, err := h.svc.CreateGoal(r.Context(), userID, domain.CreateGoalInput{
		AccountID:             accountID,
		Name:                  req.Name,
		TargetAmount:          req.TargetAmount,
		InitialSavedAmount:    req.InitialSavedAmount,
		Currency:              req.Currency,
		StartDate:             startDate,
		Deadline:              deadline,
		AlertThresholdPercent: req.AlertThresholdPercent,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toGoalResponse(goal))
}

func (h *BudgetHandler) listGoals(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	goals, err := h.svc.ListGoals(r.Context(), userID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	items := make([]goalResponse, 0, len(goals))
	for i := range goals {
		items = append(items, toGoalResponse(&goals[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *BudgetHandler) getGoal(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	goalID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	goal, err := h.svc.GetGoal(r.Context(), userID, goalID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toGoalResponse(goal))
}

func (h *BudgetHandler) updateGoal(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	goalID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req struct {
		Name                  *string `json:"name"`
		TargetAmount          *int64  `json:"target_amount"`
		Deadline              *string `json:"deadline"`
		AlertThresholdPercent *int    `json:"alert_threshold_percent"`
		IsActive              *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	var deadline *time.Time
	var clearDeadline bool
	if req.Deadline != nil {
		if *req.Deadline == "" {
			clearDeadline = true
		} else {
			d, err := time.Parse("2006-01-02", *req.Deadline)
			if err != nil {
				writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid deadline")
				return
			}
			deadline = &d
		}
	}

	goal, err := h.svc.UpdateGoal(r.Context(), userID, goalID, domain.UpdateGoalInput{
		Name:                  req.Name,
		TargetAmount:          req.TargetAmount,
		Deadline:              deadline,
		ClearDeadline:         clearDeadline,
		AlertThresholdPercent: req.AlertThresholdPercent,
		IsActive:              req.IsActive,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toGoalResponse(goal))
}

func (h *BudgetHandler) deleteGoal(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	goalID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.svc.DeleteGoal(r.Context(), userID, goalID); err != nil {
		handleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BudgetHandler) getGoalCurrent(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	goalID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	view, err := h.svc.GetCurrentGoal(r.Context(), userID, goalID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, currentGoalResponse{
		Goal:      toGoalResponse(&view.Goal),
		Remaining: view.Remaining,
		Percent:   view.Percent,
	})
}

func (h *BudgetHandler) userContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	userID, err := uuid.Parse(middleware.GetUserID(r.Context()))
	if err != nil {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user id")
		return uuid.Nil, uuid.Nil, false
	}
	correlationID := uuid.New()
	if v := r.Header.Get("X-Correlation-ID"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			correlationID = id
		}
	}
	return userID, correlationID, true
}

func (h *BudgetHandler) parseID(w http.ResponseWriter, r *http.Request, raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func handleError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "resource not found")
		return
	}
	if isValidation(err) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
}

func isValidation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "required") || strings.Contains(msg, "must be") || strings.Contains(msg, "invalid") || strings.Contains(msg, "cannot")
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	httputil.WriteError(w, status, code, message, middleware.GetRequestID(r.Context()))
}
