package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/budget-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateBudget(ctx context.Context, budget *domain.Budget, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		query := `
			INSERT INTO budgets (id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`
		_, err := tx.Exec(ctx, query,
			budget.ID, budget.UserID, budget.CategoryID, budget.Name, budget.AmountLimit, budget.Currency,
			budget.PeriodType, budget.StartDate, budget.AlertThresholdPercent, budget.IsActive,
			budget.CreatedAt, budget.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert budget: %w", err)
		}

		periodStart, periodEnd := domain.PeriodBounds(budget.PeriodType, budget.StartDate)
		if _, err := s.ensurePeriod(ctx, tx, budget, periodStart, periodEnd); err != nil {
			return err
		}

		envelope, err := events.NewEnvelope(events.TypeBudgetCreated, "budget-service", budget.UserID, correlationID, events.BudgetPayload{
			BudgetID:              budget.ID,
			UserID:                budget.UserID,
			CategoryID:            budget.CategoryID,
			Name:                  budget.Name,
			AmountLimit:           budget.AmountLimit,
			Currency:              budget.Currency,
			PeriodType:            string(budget.PeriodType),
			AlertThresholdPercent: budget.AlertThresholdPercent,
			IsActive:              budget.IsActive,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func (s *Store) ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	query := `
		SELECT id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at
		FROM budgets
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC
	`
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	defer rows.Close()
	return scanBudgets(rows)
}

func (s *Store) GetBudget(ctx context.Context, userID, budgetID uuid.UUID) (*domain.Budget, error) {
	query := `
		SELECT id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at
		FROM budgets
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := s.pool.QueryRow(ctx, query, budgetID, userID)
	return scanBudget(row)
}

func (s *Store) UpdateBudget(ctx context.Context, userID, budgetID uuid.UUID, input domain.UpdateBudgetInput, correlationID uuid.UUID) (*domain.Budget, error) {
	var updated domain.Budget

	err := s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.getBudgetTx(ctx, tx, userID, budgetID)
		if err != nil {
			return err
		}

		name := current.Name
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		limit := current.AmountLimit
		if input.AmountLimit != nil {
			limit = *input.AmountLimit
		}
		threshold := current.AlertThresholdPercent
		if input.AlertThresholdPercent != nil {
			threshold = *input.AlertThresholdPercent
		}
		isActive := current.IsActive
		if input.IsActive != nil {
			isActive = *input.IsActive
		}

		now := time.Now().UTC()
		query := `
			UPDATE budgets
			SET name = $1, amount_limit = $2, alert_threshold_percent = $3, is_active = $4, updated_at = $5
			WHERE id = $6 AND user_id = $7 AND deleted_at IS NULL
			RETURNING id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at
		`
		row := tx.QueryRow(ctx, query, name, limit, threshold, isActive, now, budgetID, userID)
		budget, err := scanBudget(row)
		if err != nil {
			return err
		}
		updated = *budget

		envelope, err := events.NewEnvelope(events.TypeBudgetUpdated, "budget-service", userID, correlationID, events.BudgetPayload{
			BudgetID:              budgetID,
			UserID:                userID,
			AmountLimit:           updated.AmountLimit,
			AlertThresholdPercent: updated.AlertThresholdPercent,
			IsActive:              updated.IsActive,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *Store) DeleteBudget(ctx context.Context, userID, budgetID uuid.UUID) error {
	now := time.Now().UTC()
	tag, err := s.pool.Exec(ctx, `
		UPDATE budgets SET deleted_at = $1, updated_at = $1, is_active = false
		WHERE id = $2 AND user_id = $3 AND deleted_at IS NULL
	`, now, budgetID, userID)
	if err != nil {
		return fmt.Errorf("delete budget: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) ListPeriods(ctx context.Context, userID, budgetID uuid.UUID) ([]domain.BudgetPeriod, error) {
	if _, err := s.GetBudget(ctx, userID, budgetID); err != nil {
		return nil, err
	}

	query := `
		SELECT id, budget_id, period_start, period_end, spent_amount, limit_amount, status, created_at, updated_at
		FROM budget_periods
		WHERE budget_id = $1
		ORDER BY period_start DESC
	`
	rows, err := s.pool.Query(ctx, query, budgetID)
	if err != nil {
		return nil, fmt.Errorf("list periods: %w", err)
	}
	defer rows.Close()
	return scanPeriods(rows)
}

func (s *Store) GetCurrentPeriod(ctx context.Context, userID, budgetID uuid.UUID) (*domain.CurrentBudgetView, error) {
	budget, err := s.GetBudget(ctx, userID, budgetID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	periodStart, periodEnd := domain.PeriodBounds(budget.PeriodType, now)

	query := `
		SELECT id, budget_id, period_start, period_end, spent_amount, limit_amount, status, created_at, updated_at
		FROM budget_periods
		WHERE budget_id = $1 AND period_start = $2
	`
	row := s.pool.QueryRow(ctx, query, budgetID, periodStart)
	period, err := scanPeriod(row)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			period = &domain.BudgetPeriod{
				BudgetID:    budgetID,
				PeriodStart: periodStart,
				PeriodEnd:   periodEnd,
				SpentAmount: 0,
				LimitAmount: budget.AmountLimit,
				Status:      domain.PeriodActive,
			}
		} else {
			return nil, err
		}
	}

	remaining := budget.AmountLimit - period.SpentAmount
	if remaining < 0 {
		remaining = 0
	}

	return &domain.CurrentBudgetView{
		Budget:    *budget,
		Period:    *period,
		Remaining: remaining,
	}, nil
}

func (s *Store) FindActiveBudgetsByCategory(ctx context.Context, userID, categoryID uuid.UUID) ([]domain.Budget, error) {
	query := `
		SELECT id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at
		FROM budgets
		WHERE user_id = $1 AND category_id = $2 AND is_active = true AND deleted_at IS NULL
	`
	rows, err := s.pool.Query(ctx, query, userID, categoryID)
	if err != nil {
		return nil, fmt.Errorf("find budgets: %w", err)
	}
	defer rows.Close()
	return scanBudgets(rows)
}

func (s *Store) DeactivateBudgetsByCategory(ctx context.Context, userID, categoryID uuid.UUID) error {
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		UPDATE budgets SET is_active = false, updated_at = $1
		WHERE user_id = $2 AND category_id = $3 AND deleted_at IS NULL
	`, now, userID, categoryID)
	return err
}

func (s *Store) getBudgetTx(ctx context.Context, tx pgx.Tx, userID, budgetID uuid.UUID) (*domain.Budget, error) {
	query := `
		SELECT id, user_id, category_id, name, amount_limit, currency, period_type, start_date, alert_threshold_percent, is_active, created_at, updated_at
		FROM budgets
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := tx.QueryRow(ctx, query, budgetID, userID)
	return scanBudget(row)
}

func scanBudget(row pgx.Row) (*domain.Budget, error) {
	var budget domain.Budget
	if err := row.Scan(
		&budget.ID, &budget.UserID, &budget.CategoryID, &budget.Name, &budget.AmountLimit, &budget.Currency,
		&budget.PeriodType, &budget.StartDate, &budget.AlertThresholdPercent, &budget.IsActive,
		&budget.CreatedAt, &budget.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan budget: %w", err)
	}
	return &budget, nil
}

func scanBudgets(rows pgx.Rows) ([]domain.Budget, error) {
	var budgets []domain.Budget
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(
			&budget.ID, &budget.UserID, &budget.CategoryID, &budget.Name, &budget.AmountLimit, &budget.Currency,
			&budget.PeriodType, &budget.StartDate, &budget.AlertThresholdPercent, &budget.IsActive,
			&budget.CreatedAt, &budget.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan budget row: %w", err)
		}
		budgets = append(budgets, budget)
	}
	return budgets, rows.Err()
}

func scanPeriod(row pgx.Row) (*domain.BudgetPeriod, error) {
	var period domain.BudgetPeriod
	if err := row.Scan(
		&period.ID, &period.BudgetID, &period.PeriodStart, &period.PeriodEnd,
		&period.SpentAmount, &period.LimitAmount, &period.Status, &period.CreatedAt, &period.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan period: %w", err)
	}
	return &period, nil
}

func scanPeriods(rows pgx.Rows) ([]domain.BudgetPeriod, error) {
	var periods []domain.BudgetPeriod
	for rows.Next() {
		var period domain.BudgetPeriod
		if err := rows.Scan(
			&period.ID, &period.BudgetID, &period.PeriodStart, &period.PeriodEnd,
			&period.SpentAmount, &period.LimitAmount, &period.Status, &period.CreatedAt, &period.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan period row: %w", err)
		}
		periods = append(periods, period)
	}
	return periods, rows.Err()
}
