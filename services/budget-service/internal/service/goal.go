package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/google/uuid"
)

func (s *BudgetService) CreateGoal(ctx context.Context, userID uuid.UUID, input domain.CreateGoalInput, correlationID uuid.UUID) (*domain.SavingsGoal, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if input.TargetAmount <= 0 {
		return nil, fmt.Errorf("target_amount must be positive")
	}
	if input.InitialSavedAmount < 0 {
		return nil, fmt.Errorf("initial_saved_amount cannot be negative")
	}
	if input.InitialSavedAmount > input.TargetAmount {
		return nil, fmt.Errorf("initial_saved_amount cannot exceed target_amount")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		return nil, fmt.Errorf("currency must be ISO 4217 code")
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
	isCompleted := input.InitialSavedAmount >= input.TargetAmount
	var completedAt *time.Time
	if isCompleted {
		completedAt = &now
	}

	goal := &domain.SavingsGoal{
		ID:                    uuid.New(),
		UserID:                userID,
		AccountID:             input.AccountID,
		Name:                  name,
		TargetAmount:          input.TargetAmount,
		SavedAmount:           input.InitialSavedAmount,
		Currency:              currency,
		StartDate:             startDate,
		Deadline:              input.Deadline,
		AlertThresholdPercent: threshold,
		IsActive:              true,
		IsCompleted:           isCompleted,
		CompletedAt:           completedAt,
		CreatedAt:             now,
		UpdatedAt:             now,
	}

	if err := s.store.CreateGoal(ctx, goal, correlationID); err != nil {
		return nil, err
	}
	return goal, nil
}

func (s *BudgetService) ListGoals(ctx context.Context, userID uuid.UUID) ([]domain.SavingsGoal, error) {
	return s.store.ListGoals(ctx, userID)
}

func (s *BudgetService) GetGoal(ctx context.Context, userID, goalID uuid.UUID) (*domain.SavingsGoal, error) {
	return s.store.GetGoal(ctx, userID, goalID)
}

func (s *BudgetService) UpdateGoal(ctx context.Context, userID, goalID uuid.UUID, input domain.UpdateGoalInput, correlationID uuid.UUID) (*domain.SavingsGoal, error) {
	if input.TargetAmount != nil && *input.TargetAmount <= 0 {
		return nil, fmt.Errorf("target_amount must be positive")
	}
	if input.AlertThresholdPercent != nil && (*input.AlertThresholdPercent < 1 || *input.AlertThresholdPercent > 100) {
		return nil, fmt.Errorf("alert_threshold_percent must be between 1 and 100")
	}
	if input.Name != nil && strings.TrimSpace(*input.Name) == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}
	return s.store.UpdateGoal(ctx, userID, goalID, input, correlationID)
}

func (s *BudgetService) DeleteGoal(ctx context.Context, userID, goalID uuid.UUID) error {
	return s.store.DeleteGoal(ctx, userID, goalID)
}

func (s *BudgetService) GetCurrentGoal(ctx context.Context, userID, goalID uuid.UUID) (*domain.CurrentGoalView, error) {
	return s.store.GetCurrentGoal(ctx, userID, goalID)
}

func (s *BudgetService) HandleGoalTransactionCreated(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	if payload.Type == "transfer" {
		return nil
	}
	delta := savingDelta(payload.Type, payload.Amount)
	if delta == 0 {
		return nil
	}
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}
	return s.store.ApplySavingDelta(ctx, payload.UserID, payload.AccountID, date, delta, correlationID)
}

func (s *BudgetService) HandleGoalTransactionUpdated(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}

	if payload.PreviousAmount != nil && payload.PreviousAccountID != nil && payload.PreviousType != nil {
		if *payload.PreviousType != "transfer" {
			prevDelta := savingDelta(*payload.PreviousType, *payload.PreviousAmount)
			if prevDelta != 0 {
				if err := s.store.ApplySavingDelta(ctx, payload.UserID, *payload.PreviousAccountID, date, -prevDelta, correlationID); err != nil {
					return err
				}
			}
		}
	}

	if payload.Type != "transfer" {
		delta := savingDelta(payload.Type, payload.Amount)
		if delta != 0 {
			return s.store.ApplySavingDelta(ctx, payload.UserID, payload.AccountID, date, delta, correlationID)
		}
	}
	return nil
}

func (s *BudgetService) HandleGoalTransactionDeleted(ctx context.Context, payload EventsTransaction, correlationID uuid.UUID) error {
	if payload.Type == "transfer" {
		return nil
	}
	delta := savingDelta(payload.Type, payload.Amount)
	if delta == 0 {
		return nil
	}
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}
	return s.store.ApplySavingDelta(ctx, payload.UserID, payload.AccountID, date, -delta, correlationID)
}

func (s *BudgetService) HandleTransferCompleted(ctx context.Context, payload EventsTransfer, correlationID uuid.UUID) error {
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return fmt.Errorf("parse transaction_date: %w", err)
	}
	if err := s.store.ApplySavingDelta(ctx, payload.UserID, payload.ToAccountID, date, payload.Amount, correlationID); err != nil {
		return err
	}
	return s.store.ApplySavingDelta(ctx, payload.UserID, payload.FromAccountID, date, -payload.Amount, correlationID)
}

func (s *BudgetService) HandleAccountDeleted(ctx context.Context, userID, accountID uuid.UUID) error {
	return s.store.DeactivateGoalsByAccount(ctx, userID, accountID)
}

func savingDelta(txType string, amount int64) int64 {
	switch txType {
	case "income":
		return amount
	case "expense":
		return -amount
	default:
		return 0
	}
}

type eventsTransfer struct {
	UserID          uuid.UUID
	FromAccountID   uuid.UUID
	ToAccountID     uuid.UUID
	Amount          int64
	TransactionDate string
}

// EventsTransfer is exported for the Kafka consumer.
type EventsTransfer = eventsTransfer
