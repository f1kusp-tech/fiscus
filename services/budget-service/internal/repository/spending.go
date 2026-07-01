package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) ApplyExpenseDelta(ctx context.Context, userID, categoryID uuid.UUID, txDate time.Time, delta int64, correlationID uuid.UUID) error {
	if delta == 0 {
		return nil
	}

	budgets, err := s.FindActiveBudgetsByCategory(ctx, userID, categoryID)
	if err != nil {
		return err
	}
	if len(budgets) == 0 {
		return nil
	}

	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for i := range budgets {
			budget := budgets[i]
			if txDate.Before(budget.StartDate) {
				continue
			}

			periodStart, periodEnd := domain.PeriodBounds(budget.PeriodType, txDate)
			period, err := s.ensurePeriod(ctx, tx, &budget, periodStart, periodEnd)
			if err != nil {
				return err
			}

			newSpent := period.SpentAmount + delta
			if newSpent < 0 {
				newSpent = 0
			}

			now := time.Now().UTC()
			status := period.Status
			if newSpent >= period.LimitAmount {
				status = domain.PeriodExceeded
			} else if status == domain.PeriodExceeded {
				status = domain.PeriodActive
			}

			query := `
				UPDATE budget_periods
				SET spent_amount = $1, status = $2, updated_at = $3
				WHERE id = $4
				RETURNING id, budget_id, period_start, period_end, spent_amount, limit_amount, status, created_at, updated_at
			`
			row := tx.QueryRow(ctx, query, newSpent, status, now, period.ID)
			updated, err := scanPeriod(row)
			if err != nil {
				return err
			}

			if err := s.checkAlerts(ctx, tx, &budget, updated, correlationID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ensurePeriod(ctx context.Context, tx pgx.Tx, budget *domain.Budget, periodStart, periodEnd time.Time) (*domain.BudgetPeriod, error) {
	now := time.Now().UTC()
	insertQuery := `
		INSERT INTO budget_periods (id, budget_id, period_start, period_end, spent_amount, limit_amount, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 0, $5, 'active', $6, $6)
		ON CONFLICT (budget_id, period_start) DO UPDATE SET updated_at = budget_periods.updated_at
		RETURNING id, budget_id, period_start, period_end, spent_amount, limit_amount, status, created_at, updated_at
	`
	row := tx.QueryRow(ctx, insertQuery, uuid.New(), budget.ID, periodStart, periodEnd, budget.AmountLimit, now)
	return scanPeriod(row)
}

func (s *Store) checkAlerts(ctx context.Context, tx pgx.Tx, budget *domain.Budget, period *domain.BudgetPeriod, correlationID uuid.UUID) error {
	if period.LimitAmount <= 0 {
		return nil
	}

	threshold := int64(budget.AlertThresholdPercent) * period.LimitAmount / 100
	if period.SpentAmount >= threshold {
		if err := s.emitThresholdIfNew(ctx, tx, budget, period, budget.AlertThresholdPercent, correlationID); err != nil {
			return err
		}
	}

	if period.SpentAmount >= period.LimitAmount {
		return s.emitThresholdIfNew(ctx, tx, budget, period, 100, correlationID)
	}
	return nil
}

func (s *Store) emitThresholdIfNew(ctx context.Context, tx pgx.Tx, budget *domain.Budget, period *domain.BudgetPeriod, thresholdPercent int, correlationID uuid.UUID) error {
	query := `
		INSERT INTO budget_threshold_log (id, budget_period_id, threshold_percent)
		VALUES ($1, $2, $3)
		ON CONFLICT (budget_period_id, threshold_percent) DO NOTHING
		RETURNING id
	`
	var id uuid.UUID
	err := tx.QueryRow(ctx, query, uuid.New(), period.ID, thresholdPercent).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("threshold log: %w", err)
	}

	alert := events.BudgetAlertPayload{
		BudgetID:     budget.ID,
		UserID:       budget.UserID,
		CategoryID:   budget.CategoryID,
		PeriodStart:  period.PeriodStart.Format("2006-01-02"),
		PeriodEnd:    period.PeriodEnd.Format("2006-01-02"),
		SpentAmount:  period.SpentAmount,
		LimitAmount:  period.LimitAmount,
	}

	if thresholdPercent >= 100 {
		alert.ThresholdPercent = 100
		envelope, err := events.NewEnvelope(events.TypeBudgetExceeded, "budget-service", budget.UserID, correlationID, alert)
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	}

	alert.ThresholdPercent = thresholdPercent
	envelope, err := events.NewEnvelope(events.TypeBudgetThresholdReached, "budget-service", budget.UserID, correlationID, alert)
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, envelope)
}
