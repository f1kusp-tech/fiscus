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

func (s *Store) CreateGoal(ctx context.Context, goal *domain.SavingsGoal, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		query := `
			INSERT INTO savings_goals (
				id, user_id, account_id, name, target_amount, saved_amount, currency,
				start_date, deadline, alert_threshold_percent, is_active, is_completed,
				created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, false, $12, $13)
		`
		_, err := tx.Exec(ctx, query,
			goal.ID, goal.UserID, goal.AccountID, goal.Name, goal.TargetAmount, goal.SavedAmount,
			goal.Currency, goal.StartDate, goal.Deadline, goal.AlertThresholdPercent, goal.IsActive,
			goal.CreatedAt, goal.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert goal: %w", err)
		}

		envelope, err := events.NewEnvelope(events.TypeGoalCreated, "budget-service", goal.UserID, correlationID, events.GoalPayload{
			GoalID:                goal.ID,
			UserID:                goal.UserID,
			AccountID:             goal.AccountID,
			Name:                  goal.Name,
			TargetAmount:          goal.TargetAmount,
			SavedAmount:           goal.SavedAmount,
			Currency:              goal.Currency,
			AlertThresholdPercent: goal.AlertThresholdPercent,
			IsActive:              goal.IsActive,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func (s *Store) ListGoals(ctx context.Context, userID uuid.UUID) ([]domain.SavingsGoal, error) {
	query := `
		SELECT id, user_id, account_id, name, target_amount, saved_amount, currency,
		       start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
		       created_at, updated_at
		FROM savings_goals
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC
	`
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	defer rows.Close()
	return scanGoals(rows)
}

func (s *Store) GetGoal(ctx context.Context, userID, goalID uuid.UUID) (*domain.SavingsGoal, error) {
	query := `
		SELECT id, user_id, account_id, name, target_amount, saved_amount, currency,
		       start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
		       created_at, updated_at
		FROM savings_goals
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := s.pool.QueryRow(ctx, query, goalID, userID)
	return scanGoal(row)
}

func (s *Store) UpdateGoal(ctx context.Context, userID, goalID uuid.UUID, input domain.UpdateGoalInput, correlationID uuid.UUID) (*domain.SavingsGoal, error) {
	var updated domain.SavingsGoal

	err := s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.getGoalTx(ctx, tx, userID, goalID)
		if err != nil {
			return err
		}

		name := current.Name
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		target := current.TargetAmount
		if input.TargetAmount != nil {
			target = *input.TargetAmount
		}
		deadline := current.Deadline
		if input.ClearDeadline {
			deadline = nil
		} else if input.Deadline != nil {
			deadline = input.Deadline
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
			UPDATE savings_goals
			SET name = $1, target_amount = $2, deadline = $3, alert_threshold_percent = $4,
			    is_active = $5, updated_at = $6
			WHERE id = $7 AND user_id = $8 AND deleted_at IS NULL
			RETURNING id, user_id, account_id, name, target_amount, saved_amount, currency,
			          start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
			          created_at, updated_at
		`
		row := tx.QueryRow(ctx, query, name, target, deadline, threshold, isActive, now, goalID, userID)
		goal, err := scanGoal(row)
		if err != nil {
			return err
		}
		updated = *goal

		envelope, err := events.NewEnvelope(events.TypeGoalUpdated, "budget-service", userID, correlationID, events.GoalPayload{
			GoalID:                goalID,
			UserID:                userID,
			AccountID:             updated.AccountID,
			TargetAmount:          updated.TargetAmount,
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

func (s *Store) DeleteGoal(ctx context.Context, userID, goalID uuid.UUID) error {
	now := time.Now().UTC()
	tag, err := s.pool.Exec(ctx, `
		UPDATE savings_goals SET deleted_at = $1, updated_at = $1, is_active = false
		WHERE id = $2 AND user_id = $3 AND deleted_at IS NULL
	`, now, goalID, userID)
	if err != nil {
		return fmt.Errorf("delete goal: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetCurrentGoal(ctx context.Context, userID, goalID uuid.UUID) (*domain.CurrentGoalView, error) {
	goal, err := s.GetGoal(ctx, userID, goalID)
	if err != nil {
		return nil, err
	}

	remaining := goal.TargetAmount - goal.SavedAmount
	if remaining < 0 {
		remaining = 0
	}

	pct := 0
	if goal.TargetAmount > 0 {
		pct = int(goal.SavedAmount * 100 / goal.TargetAmount)
		if pct > 100 {
			pct = 100
		}
	}

	return &domain.CurrentGoalView{
		Goal:      *goal,
		Remaining: remaining,
		Percent:   pct,
	}, nil
}

func (s *Store) FindActiveGoalsByAccount(ctx context.Context, userID, accountID uuid.UUID) ([]domain.SavingsGoal, error) {
	query := `
		SELECT id, user_id, account_id, name, target_amount, saved_amount, currency,
		       start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
		       created_at, updated_at
		FROM savings_goals
		WHERE user_id = $1 AND account_id = $2 AND is_active = true AND is_completed = false AND deleted_at IS NULL
	`
	rows, err := s.pool.Query(ctx, query, userID, accountID)
	if err != nil {
		return nil, fmt.Errorf("find goals: %w", err)
	}
	defer rows.Close()
	return scanGoals(rows)
}

func (s *Store) DeactivateGoalsByAccount(ctx context.Context, userID, accountID uuid.UUID) error {
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		UPDATE savings_goals SET is_active = false, updated_at = $1
		WHERE user_id = $2 AND account_id = $3 AND deleted_at IS NULL
	`, now, userID, accountID)
	return err
}

func (s *Store) getGoalTx(ctx context.Context, tx pgx.Tx, userID, goalID uuid.UUID) (*domain.SavingsGoal, error) {
	query := `
		SELECT id, user_id, account_id, name, target_amount, saved_amount, currency,
		       start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
		       created_at, updated_at
		FROM savings_goals
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := tx.QueryRow(ctx, query, goalID, userID)
	return scanGoal(row)
}

func scanGoal(row pgx.Row) (*domain.SavingsGoal, error) {
	var goal domain.SavingsGoal
	if err := row.Scan(
		&goal.ID, &goal.UserID, &goal.AccountID, &goal.Name, &goal.TargetAmount, &goal.SavedAmount,
		&goal.Currency, &goal.StartDate, &goal.Deadline, &goal.AlertThresholdPercent,
		&goal.IsActive, &goal.IsCompleted, &goal.CompletedAt, &goal.CreatedAt, &goal.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan goal: %w", err)
	}
	return &goal, nil
}

func scanGoals(rows pgx.Rows) ([]domain.SavingsGoal, error) {
	var goals []domain.SavingsGoal
	for rows.Next() {
		var goal domain.SavingsGoal
		if err := rows.Scan(
			&goal.ID, &goal.UserID, &goal.AccountID, &goal.Name, &goal.TargetAmount, &goal.SavedAmount,
			&goal.Currency, &goal.StartDate, &goal.Deadline, &goal.AlertThresholdPercent,
			&goal.IsActive, &goal.IsCompleted, &goal.CompletedAt, &goal.CreatedAt, &goal.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan goal row: %w", err)
		}
		goals = append(goals, goal)
	}
	return goals, rows.Err()
}
