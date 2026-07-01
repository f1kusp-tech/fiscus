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

func (s *Store) ApplySavingDelta(ctx context.Context, userID, accountID uuid.UUID, txDate time.Time, delta int64, correlationID uuid.UUID) error {
	if delta == 0 {
		return nil
	}

	goals, err := s.FindActiveGoalsByAccount(ctx, userID, accountID)
	if err != nil {
		return err
	}
	if len(goals) == 0 {
		return nil
	}

	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for i := range goals {
			goal := goals[i]
			if txDate.Before(goal.StartDate) {
				continue
			}

			newSaved := goal.SavedAmount + delta
			if newSaved < 0 {
				newSaved = 0
			}

			now := time.Now().UTC()
			isCompleted := newSaved >= goal.TargetAmount
			var completedAt *time.Time
			if isCompleted {
				completedAt = &now
			}

			query := `
				UPDATE savings_goals
				SET saved_amount = $1, is_completed = $2, completed_at = $3, updated_at = $4
				WHERE id = $5
				RETURNING id, user_id, account_id, name, target_amount, saved_amount, currency,
				          start_date, deadline, alert_threshold_percent, is_active, is_completed, completed_at,
				          created_at, updated_at
			`
			row := tx.QueryRow(ctx, query, newSaved, isCompleted, completedAt, now, goal.ID)
			updated, err := scanGoal(row)
			if err != nil {
				return err
			}

			if err := s.checkGoalMilestones(ctx, tx, updated, correlationID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) checkGoalMilestones(ctx context.Context, tx pgx.Tx, goal *domain.SavingsGoal, correlationID uuid.UUID) error {
	if goal.TargetAmount <= 0 {
		return nil
	}

	threshold := int64(goal.AlertThresholdPercent) * goal.TargetAmount / 100
	if goal.SavedAmount >= threshold {
		if err := s.emitGoalMilestoneIfNew(ctx, tx, goal, goal.AlertThresholdPercent, correlationID); err != nil {
			return err
		}
	}

	if goal.SavedAmount >= goal.TargetAmount {
		return s.emitGoalMilestoneIfNew(ctx, tx, goal, 100, correlationID)
	}
	return nil
}

func (s *Store) emitGoalMilestoneIfNew(ctx context.Context, tx pgx.Tx, goal *domain.SavingsGoal, thresholdPercent int, correlationID uuid.UUID) error {
	query := `
		INSERT INTO goal_milestone_log (id, goal_id, threshold_percent)
		VALUES ($1, $2, $3)
		ON CONFLICT (goal_id, threshold_percent) DO NOTHING
		RETURNING id
	`
	var id uuid.UUID
	err := tx.QueryRow(ctx, query, uuid.New(), goal.ID, thresholdPercent).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("goal milestone log: %w", err)
	}

	var deadline *string
	if goal.Deadline != nil {
		d := goal.Deadline.Format("2006-01-02")
		deadline = &d
	}

	alert := events.GoalAlertPayload{
		GoalID:       goal.ID,
		UserID:       goal.UserID,
		AccountID:    goal.AccountID,
		Name:         goal.Name,
		TargetAmount: goal.TargetAmount,
		SavedAmount:  goal.SavedAmount,
		Deadline:     deadline,
	}

	if thresholdPercent >= 100 {
		alert.ThresholdPercent = 100
		envelope, err := events.NewEnvelope(events.TypeGoalCompleted, "budget-service", goal.UserID, correlationID, alert)
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	}

	alert.ThresholdPercent = thresholdPercent
	envelope, err := events.NewEnvelope(events.TypeGoalMilestoneReached, "budget-service", goal.UserID, correlationID, alert)
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, envelope)
}
