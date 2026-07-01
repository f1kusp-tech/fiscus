package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/httputil"
	"github.com/fiscus/fiscus/pkg/middleware"
	"github.com/fiscus/fiscus/services/ledger-service/internal/domain"
	"github.com/fiscus/fiscus/services/ledger-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type LedgerHandler struct {
	svc *service.LedgerService
}

func NewLedgerHandler(svc *service.LedgerService) *LedgerHandler {
	return &LedgerHandler{svc: svc}
}

func (h *LedgerHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/health", h.health)

	r.Route("/accounts", func(r chi.Router) {
		r.With(middleware.RequireUserID).Get("/", h.listAccounts)
		r.With(middleware.RequireUserID).Post("/", h.createAccount)
		r.With(middleware.RequireUserID).Get("/{id}", h.getAccount)
		r.With(middleware.RequireUserID).Patch("/{id}", h.updateAccount)
		r.With(middleware.RequireUserID).Delete("/{id}", h.deleteAccount)
	})

	r.Route("/categories", func(r chi.Router) {
		r.With(middleware.RequireUserID).Get("/", h.listCategories)
		r.With(middleware.RequireUserID).Post("/", h.createCategory)
		r.With(middleware.RequireUserID).Get("/{id}", h.getCategory)
		r.With(middleware.RequireUserID).Patch("/{id}", h.updateCategory)
		r.With(middleware.RequireUserID).Delete("/{id}", h.deleteCategory)
	})

	r.Route("/transactions", func(r chi.Router) {
		r.With(middleware.RequireUserID).Get("/", h.listTransactions)
		r.With(middleware.RequireUserID).Post("/", h.createTransaction)
		r.With(middleware.RequireUserID).Get("/{id}", h.getTransaction)
		r.With(middleware.RequireUserID).Patch("/{id}", h.updateTransaction)
		r.With(middleware.RequireUserID).Delete("/{id}", h.deleteTransaction)
	})

	r.With(middleware.RequireUserID).Post("/transfers", h.createTransfer)

	return r
}

func (h *LedgerHandler) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *LedgerHandler) createAccount(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		Name           string `json:"name"`
		Type           string `json:"type"`
		Currency       string `json:"currency"`
		InitialBalance int64  `json:"initial_balance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	account, err := h.svc.CreateAccount(r.Context(), userID, domain.CreateAccountInput{
		Name:           req.Name,
		Type:           domain.AccountType(req.Type),
		Currency:       req.Currency,
		InitialBalance: req.InitialBalance,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toAccountResponse(account))
}

func (h *LedgerHandler) listAccounts(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	accounts, err := h.svc.ListAccounts(r.Context(), userID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	items := make([]accountResponse, 0, len(accounts))
	for i := range accounts {
		items = append(items, toAccountResponse(&accounts[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *LedgerHandler) getAccount(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	accountID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	account, err := h.svc.GetAccount(r.Context(), userID, accountID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toAccountResponse(account))
}

func (h *LedgerHandler) updateAccount(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	accountID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req struct {
		Name       *string `json:"name"`
		IsArchived *bool   `json:"is_archived"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	account, err := h.svc.UpdateAccount(r.Context(), userID, accountID, domain.UpdateAccountInput{
		Name:       req.Name,
		IsArchived: req.IsArchived,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toAccountResponse(account))
}

func (h *LedgerHandler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	accountID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.svc.DeleteAccount(r.Context(), userID, accountID, correlationID); err != nil {
		handleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *LedgerHandler) createCategory(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		ParentID *string `json:"parent_id"`
		Name     string  `json:"name"`
		Type     string  `json:"type"`
		Icon     *string `json:"icon"`
		Color    *string `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	var parentID *uuid.UUID
	if req.ParentID != nil {
		id, err := uuid.Parse(*req.ParentID)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid parent_id")
			return
		}
		parentID = &id
	}

	category, err := h.svc.CreateCategory(r.Context(), userID, domain.CreateCategoryInput{
		ParentID: parentID,
		Name:     req.Name,
		Type:     domain.CategoryType(req.Type),
		Icon:     req.Icon,
		Color:    req.Color,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toCategoryResponse(category))
}

func (h *LedgerHandler) listCategories(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	categories, err := h.svc.ListCategories(r.Context(), userID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	items := make([]categoryResponse, 0, len(categories))
	for i := range categories {
		items = append(items, toCategoryResponse(&categories[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *LedgerHandler) getCategory(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	categoryID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	category, err := h.svc.GetCategory(r.Context(), userID, categoryID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toCategoryResponse(category))
}

func (h *LedgerHandler) updateCategory(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	categoryID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req struct {
		Name  *string `json:"name"`
		Icon  *string `json:"icon"`
		Color *string `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	category, err := h.svc.UpdateCategory(r.Context(), userID, categoryID, domain.UpdateCategoryInput{
		Name:  req.Name,
		Icon:  req.Icon,
		Color: req.Color,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toCategoryResponse(category))
}

func (h *LedgerHandler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	categoryID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), userID, categoryID, correlationID); err != nil {
		handleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *LedgerHandler) createTransaction(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		AccountID       string  `json:"account_id"`
		CategoryID      *string `json:"category_id"`
		Type            string  `json:"type"`
		Amount          int64   `json:"amount"`
		Description     *string `json:"description"`
		Notes           *string `json:"notes"`
		TransactionDate string  `json:"transaction_date"`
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
	var categoryID *uuid.UUID
	if req.CategoryID != nil {
		id, err := uuid.Parse(*req.CategoryID)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid category_id")
			return
		}
		categoryID = &id
	}
	txDate, err := time.Parse("2006-01-02", req.TransactionDate)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid transaction_date")
		return
	}

	tx, err := h.svc.CreateTransaction(r.Context(), userID, domain.CreateTransactionInput{
		AccountID:       accountID,
		CategoryID:      categoryID,
		Type:            domain.TransactionType(req.Type),
		Amount:          req.Amount,
		Description:     req.Description,
		Notes:           req.Notes,
		TransactionDate: txDate,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toTransactionResponse(tx))
}

func (h *LedgerHandler) listTransactions(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}

	filter := domain.TransactionFilter{
		Page:  queryInt(r, "page", 1),
		Limit: queryInt(r, "limit", 20),
	}
	if v := r.URL.Query().Get("account_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid account_id")
			return
		}
		filter.AccountID = &id
	}
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid from date")
			return
		}
		filter.From = &t
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid to date")
			return
		}
		filter.To = &t
	}

	items, total, err := h.svc.ListTransactions(r.Context(), userID, filter)
	if err != nil {
		handleError(w, r, err)
		return
	}

	resp := make([]transactionResponse, 0, len(items))
	for i := range items {
		resp = append(resp, toTransactionResponse(&items[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"items": resp,
		"total": total,
		"page":  filter.Page,
		"limit": filter.Limit,
	})
}

func (h *LedgerHandler) getTransaction(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := h.userContext(w, r)
	if !ok {
		return
	}
	transactionID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	tx, err := h.svc.GetTransaction(r.Context(), userID, transactionID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toTransactionResponse(tx))
}

func (h *LedgerHandler) updateTransaction(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	transactionID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req struct {
		AccountID       *string `json:"account_id"`
		CategoryID      *string `json:"category_id"`
		Type            *string `json:"type"`
		Amount          *int64  `json:"amount"`
		Description     *string `json:"description"`
		Notes           *string `json:"notes"`
		TransactionDate *string `json:"transaction_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	input := domain.UpdateTransactionInput{
		Description: req.Description,
		Notes:       req.Notes,
		Amount:      req.Amount,
	}
	if req.AccountID != nil {
		id, err := uuid.Parse(*req.AccountID)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid account_id")
			return
		}
		input.AccountID = &id
	}
	if req.CategoryID != nil {
		id, err := uuid.Parse(*req.CategoryID)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid category_id")
			return
		}
		input.CategoryID = &id
	}
	if req.Type != nil {
		t := domain.TransactionType(*req.Type)
		input.Type = &t
	}
	if req.TransactionDate != nil {
		t, err := time.Parse("2006-01-02", *req.TransactionDate)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid transaction_date")
			return
		}
		input.TransactionDate = &t
	}

	tx, err := h.svc.UpdateTransaction(r.Context(), userID, transactionID, input, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toTransactionResponse(tx))
}

func (h *LedgerHandler) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}
	transactionID, ok := h.parseID(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.svc.DeleteTransaction(r.Context(), userID, transactionID, correlationID); err != nil {
		handleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *LedgerHandler) createTransfer(w http.ResponseWriter, r *http.Request) {
	userID, correlationID, ok := h.userContext(w, r)
	if !ok {
		return
	}

	var req struct {
		FromAccountID   string  `json:"from_account_id"`
		ToAccountID     string  `json:"to_account_id"`
		Amount          int64   `json:"amount"`
		Description     *string `json:"description"`
		TransactionDate string  `json:"transaction_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid request body")
		return
	}

	fromID, err := uuid.Parse(req.FromAccountID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid from_account_id")
		return
	}
	toID, err := uuid.Parse(req.ToAccountID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid to_account_id")
		return
	}
	txDate, err := time.Parse("2006-01-02", req.TransactionDate)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid transaction_date")
		return
	}

	fromTx, toTx, err := h.svc.CreateTransfer(r.Context(), userID, domain.CreateTransferInput{
		FromAccountID:   fromID,
		ToAccountID:     toID,
		Amount:          req.Amount,
		Description:     req.Description,
		TransactionDate: txDate,
	}, correlationID)
	if err != nil {
		handleError(w, r, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"from": toTransactionResponse(fromTx),
		"to":   toTransactionResponse(toTx),
	})
}

func (h *LedgerHandler) userContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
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

func (h *LedgerHandler) parseID(w http.ResponseWriter, r *http.Request, raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid id")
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

func handleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, domain.ErrConflict):
		writeError(w, r, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrBusinessRule):
		writeError(w, r, http.StatusUnprocessableEntity, "BUSINESS_RULE", err.Error())
	default:
		if isValidationMessage(err) {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		writeError(w, r, http.StatusInternalServerError, "INTERNAL", "internal server error")
	}
}

func isValidationMessage(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "required") ||
		strings.Contains(msg, "must be") ||
		strings.Contains(msg, "invalid")
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	httputil.WriteError(w, status, code, message, middleware.GetRequestID(r.Context()))
}
