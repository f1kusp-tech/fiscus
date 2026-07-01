package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/fiscus/fiscus/services/budget-service/internal/repository"
	"github.com/google/uuid"
)

type BudgetService struct {
	store *repository.Store
}

func NewBudgetService(store *repository.Store) *BudgetService {
	return &BudgetService{store: store}
}

func (s *BudgetService) CreateBudget(ctx context.Context, userID uuid.UUID, input domain.CreateBudgetInput, correlationID uuid.UUID) (*domain.Budget, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if input.AmountLimit <= 0 {
		return nil, fmt.Errorf("amount_limit must be positive")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		return nil, fmt.Errorf("currency must be ISO 4217 code")
	}
	if !isValidPeriodType(input.PeriodType) {
		return nil, fmt.Errorf("invalid period_type")
	}
	threshold := input.AlertThresholdPercent
	if threshold == 0 {
		threshold = 80
	}
	if threshold < 1 || threshold > 100 {
		return nil, fmt.Errorf("alert_threshold_percent must be between 1 and 100")
	}

	startDate := input.StartDate
	if startDate.IsZero() {
		startDate = time.Now().UTC()
	}
	startDate = time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, time.UTC)

	now := time.Now().UTC()
	budget := &domain.Budget{
		ID:                    uuid.New(),
		UserID:                userID,
		CategoryID:            input.CategoryID,
		Name:                  name,
		AmountLimit:           input.AmountLimit,
		Currency:              currency,
		PeriodType:            input.PeriodType,
		StartDate:             startDate,
		AlertThresholdPercent: threshold,
		IsActive:              true,
		CreatedAt:             now,
		UpdatedAt:             now,
	}

	if err := s.store.CreateBudget(ctx, budget, correlationID); err != nil {
		return nil, err
	}
	return budget, nil
}

func (s *BudgetService) ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	return s.store.ListBudgets(ctx, userID)
}

func (s *BudgetService) GetBudget(ctx context.Context, userID, budgetID uuid.UUID) (*domain.Budget, error) {
	return s.store.GetBudget(ctx, userID, budgetID)
}

func (s *BudgetService) UpdateBudget(ctx context.Context, userID, budgetID uuid.UUID, input domain.UpdateBudgetInput, correlationID uuid.UUID) (*domain.Budget, error) {
	if input.AmountLimit != nil && *input.AmountLimit <= 0 {
		return nil, fmt.Errorf("amount_limit must be positive")
	}
	if input.AlertThresholdPercent != nil && (*input.AlertThresholdPercent < 1 || *input.AlertThresholdPercent > 100) {
		return nil, fmt.Errorf("alert_threshold_percent must be between 1 and 100")
	}
	if input.Name != nil && strings.TrimSpace(*input.Name) == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}
	return s.store.UpdateBudget(ctx, userID, budgetID, input, correlationID)
}

func (s *BudgetService) DeleteBudget(ctx context.Context, userID, budgetID uuid.UUID) error {
	return s.store.DeleteBudget(ctx, userID, budgetID)
}

func (s *BudgetService) ListPeriods(ctx context.Context, userID, budgetID uuid.UUID) ([]domain.BudgetPeriod, error) {
	return s.store.ListPeriods(ctx, userID, budgetID)
}

func (s *BudgetService) GetCurrent(ctx context.Context, userID, budgetID uuid.UUID) (*domain.CurrentBudgetView, error) {
	return s.store.GetCurrentPeriod(ctx, userID, budgetID)
}

func (s *BudgetService) HandleTransactionCreated(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	if payload.Type != "expense" || payload.CategoryID == nil {
		return nil
	}
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}
	return s.store.ApplyExpenseDelta(ctx, payload.UserID, *payload.CategoryID, date, payload.Amount, correlationID)
}

func (s *BudgetService) HandleTransactionUpdated(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}

	if payload.PreviousCategoryID != nil && payload.PreviousAmount != nil {
		if err := s.store.ApplyExpenseDelta(ctx, payload.UserID, *payload.PreviousCategoryID, date, -*payload.PreviousAmount, correlationID); err != nil {
			return err
		}
	}

	if payload.Type == "expense" && payload.CategoryID != nil {
		return s.store.ApplyExpenseDelta(ctx, payload.UserID, *payload.CategoryID, date, payload.Amount, correlationID)
	}
	return nil
}

func (s *BudgetService) HandleTransactionDeleted(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	if payload.Type != "expense" || payload.CategoryID == nil {
		return nil
	}
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}
	return s.store.ApplyExpenseDelta(ctx, payload.UserID, *payload.CategoryID, date, -payload.Amount, correlationID)
}

func (s *BudgetService) HandleCategoryDeleted(ctx context.Context, userID, categoryID uuid.UUID) error {
	return s.store.DeactivateBudgetsByCategory(ctx, userID, categoryID)
}

type EventsTransaction struct {
	UserID             uuid.UUID
	AccountID          uuid.UUID
	CategoryID         *uuid.UUID
	Type               string
	Amount             int64
	TransactionDate    string
	PreviousAmount     *int64
	PreviousCategoryID *uuid.UUID
	PreviousAccountID  *uuid.UUID
	PreviousType       *string
}

func isValidPeriodType(t domain.PeriodType) bool {
	switch t {
	case domain.PeriodWeekly, domain.PeriodMonthly, domain.PeriodYearly:
		return true
	default:
		return false
	}
}
