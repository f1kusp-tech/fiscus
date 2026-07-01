package domain

import "time"

type Dashboard struct {
	Currency     string `json:"currency"`
	TotalIncome  int64  `json:"total_income"`
	TotalExpense int64  `json:"total_expense"`
	Net          int64  `json:"net"`
	Month        int    `json:"month"`
	Year         int    `json:"year"`
}

type CashflowPoint struct {
	Date    string `json:"date"`
	Income  int64  `json:"income"`
	Expense int64  `json:"expense"`
	Net     int64  `json:"net"`
}

type CategoryPoint struct {
	CategoryID string `json:"category_id"`
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
}

type BalancePoint struct {
	Date    string `json:"date"`
	Balance int64  `json:"balance"`
}

type TransactionDelta struct {
	UserID          string
	AccountID       string
	CategoryID      *string
	Type            string
	Amount          int64
	Currency        string
	TransactionDate time.Time
}
