package handler

import (
	"time"

	"github.com/fiscus/fiscus/services/ledger-service/internal/domain"
)

type accountResponse struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Currency       string `json:"currency"`
	InitialBalance int64  `json:"initial_balance"`
	CurrentBalance int64  `json:"current_balance"`
	IsArchived     bool   `json:"is_archived"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type categoryResponse struct {
	ID        string  `json:"id"`
	UserID    string  `json:"user_id"`
	ParentID  *string `json:"parent_id"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Icon      *string `json:"icon"`
	Color     *string `json:"color"`
	IsSystem  bool    `json:"is_system"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type transactionResponse struct {
	ID              string  `json:"id"`
	UserID          string  `json:"user_id"`
	AccountID       string  `json:"account_id"`
	CategoryID      *string `json:"category_id"`
	Type            string  `json:"type"`
	Amount          int64   `json:"amount"`
	Currency        string  `json:"currency"`
	Description     *string `json:"description"`
	Notes           *string `json:"notes"`
	TransactionDate string  `json:"transaction_date"`
	TransferPairID  *string `json:"transfer_pair_id"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

func toAccountResponse(account *domain.Account) accountResponse {
	return accountResponse{
		ID:             account.ID.String(),
		UserID:         account.UserID.String(),
		Name:           account.Name,
		Type:           string(account.Type),
		Currency:       account.Currency,
		InitialBalance: account.InitialBalance,
		CurrentBalance: account.CurrentBalance,
		IsArchived:     account.IsArchived,
		CreatedAt:      formatTime(account.CreatedAt),
		UpdatedAt:      formatTime(account.UpdatedAt),
	}
}

func toCategoryResponse(category *domain.Category) categoryResponse {
	var parentID *string
	if category.ParentID != nil {
		v := category.ParentID.String()
		parentID = &v
	}
	return categoryResponse{
		ID:        category.ID.String(),
		UserID:    category.UserID.String(),
		ParentID:  parentID,
		Name:      category.Name,
		Type:      string(category.Type),
		Icon:      category.Icon,
		Color:     category.Color,
		IsSystem:  category.IsSystem,
		CreatedAt: formatTime(category.CreatedAt),
		UpdatedAt: formatTime(category.UpdatedAt),
	}
}

func toTransactionResponse(tx *domain.Transaction) transactionResponse {
	var categoryID *string
	if tx.CategoryID != nil {
		v := tx.CategoryID.String()
		categoryID = &v
	}
	var pairID *string
	if tx.TransferPairID != nil {
		v := tx.TransferPairID.String()
		pairID = &v
	}
	return transactionResponse{
		ID:              tx.ID.String(),
		UserID:          tx.UserID.String(),
		AccountID:       tx.AccountID.String(),
		CategoryID:      categoryID,
		Type:            string(tx.Type),
		Amount:          tx.Amount,
		Currency:        tx.Currency,
		Description:     tx.Description,
		Notes:           tx.Notes,
		TransactionDate: tx.TransactionDate.Format("2006-01-02"),
		TransferPairID:  pairID,
		CreatedAt:       formatTime(tx.CreatedAt),
		UpdatedAt:       formatTime(tx.UpdatedAt),
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
