package handler

import (
	"time"

	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/google/uuid"
)

type budgetResponse struct {
	ID                    string `json:"id"`
	UserID                string `json:"user_id"`
	CategoryID            string `json:"category_id"`
	Name                  string `json:"name"`
	AmountLimit           int64  `json:"amount_limit"`
	Currency              string `json:"currency"`
	PeriodType            string `json:"period_type"`
	StartDate             string `json:"start_date"`
	AlertThresholdPercent int    `json:"alert_threshold_percent"`
	IsActive              bool   `json:"is_active"`
	CreatedAt             string `json:"created_at"`
	UpdatedAt             string `json:"updated_at"`
}

type periodResponse struct {
	ID          string `json:"id"`
	BudgetID    string `json:"budget_id"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
	SpentAmount int64  `json:"spent_amount"`
	LimitAmount int64  `json:"limit_amount"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type currentBudgetResponse struct {
	Budget    budgetResponse `json:"budget"`
	Period    periodResponse `json:"period"`
	Remaining int64          `json:"remaining"`
}

type goalResponse struct {
	ID                    string  `json:"id"`
	UserID                string  `json:"user_id"`
	AccountID             string  `json:"account_id"`
	Name                  string  `json:"name"`
	TargetAmount          int64   `json:"target_amount"`
	SavedAmount           int64   `json:"saved_amount"`
	Currency              string  `json:"currency"`
	StartDate             string  `json:"start_date"`
	Deadline              *string `json:"deadline,omitempty"`
	AlertThresholdPercent int     `json:"alert_threshold_percent"`
	IsActive              bool    `json:"is_active"`
	IsCompleted           bool    `json:"is_completed"`
	CompletedAt           *string `json:"completed_at,omitempty"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
}

type currentGoalResponse struct {
	Goal      goalResponse `json:"goal"`
	Remaining int64        `json:"remaining"`
	Percent   int          `json:"percent"`
}

func toGoalResponse(goal *domain.SavingsGoal) goalResponse {
	resp := goalResponse{
		ID:                    goal.ID.String(),
		UserID:                goal.UserID.String(),
		AccountID:             goal.AccountID.String(),
		Name:                  goal.Name,
		TargetAmount:          goal.TargetAmount,
		SavedAmount:           goal.SavedAmount,
		Currency:              goal.Currency,
		StartDate:             goal.StartDate.Format("2006-01-02"),
		AlertThresholdPercent: goal.AlertThresholdPercent,
		IsActive:              goal.IsActive,
		IsCompleted:           goal.IsCompleted,
		CreatedAt:             formatTime(goal.CreatedAt),
		UpdatedAt:             formatTime(goal.UpdatedAt),
	}
	if goal.Deadline != nil {
		d := goal.Deadline.Format("2006-01-02")
		resp.Deadline = &d
	}
	if goal.CompletedAt != nil {
		c := formatTime(*goal.CompletedAt)
		resp.CompletedAt = &c
	}
	return resp
}

func toBudgetResponse(budget *domain.Budget) budgetResponse {
	return budgetResponse{
		ID:                    budget.ID.String(),
		UserID:                budget.UserID.String(),
		CategoryID:            budget.CategoryID.String(),
		Name:                  budget.Name,
		AmountLimit:           budget.AmountLimit,
		Currency:              budget.Currency,
		PeriodType:            string(budget.PeriodType),
		StartDate:             budget.StartDate.Format("2006-01-02"),
		AlertThresholdPercent: budget.AlertThresholdPercent,
		IsActive:              budget.IsActive,
		CreatedAt:             formatTime(budget.CreatedAt),
		UpdatedAt:             formatTime(budget.UpdatedAt),
	}
}

func toPeriodResponse(period *domain.BudgetPeriod) periodResponse {
	resp := periodResponse{
		PeriodStart: period.PeriodStart.Format("2006-01-02"),
		PeriodEnd:   period.PeriodEnd.Format("2006-01-02"),
		SpentAmount: period.SpentAmount,
		LimitAmount: period.LimitAmount,
		Status:      string(period.Status),
	}
	if period.ID != uuid.Nil {
		resp.ID = period.ID.String()
	}
	if period.BudgetID != uuid.Nil {
		resp.BudgetID = period.BudgetID.String()
	}
	if !period.CreatedAt.IsZero() {
		resp.CreatedAt = formatTime(period.CreatedAt)
	}
	if !period.UpdatedAt.IsZero() {
		resp.UpdatedAt = formatTime(period.UpdatedAt)
	}
	return resp
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
