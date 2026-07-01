package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/processed"
	"github.com/fiscus/fiscus/services/notification-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) MarkEventProcessed(ctx context.Context, eventID uuid.UUID, eventType string) (bool, error) {
	query := `
		INSERT INTO processed_events (event_id, event_type)
		VALUES ($1, $2)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING event_id
	`
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, query, eventID, eventType).Scan(&id)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mark processed: %w", err)
	}
	return true, nil
}

func (s *Store) IsEventProcessed(ctx context.Context, eventID uuid.UUID) (bool, error) {
	return processed.IsProcessed(ctx, s.pool, eventID)
}

func (s *Store) FinishEvent(ctx context.Context, eventID uuid.UUID, eventType string) error {
	return processed.Mark(ctx, s.pool, eventID, eventType)
}

func (s *Store) EnsurePreferences(ctx context.Context, userID uuid.UUID) error {
	query := `
		INSERT INTO notification_preferences (user_id)
		VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
	`
	_, err := s.pool.Exec(ctx, query, userID)
	return err
}

func (s *Store) GetPreferences(ctx context.Context, userID uuid.UUID) (*domain.Preferences, error) {
	if err := s.EnsurePreferences(ctx, userID); err != nil {
		return nil, err
	}

	query := `
		SELECT user_id, in_app_enabled, email_enabled, budget_alerts, weekly_summary, created_at, updated_at
		FROM notification_preferences
		WHERE user_id = $1
	`
	row := s.pool.QueryRow(ctx, query, userID)

	var prefs domain.Preferences
	if err := row.Scan(
		&prefs.UserID, &prefs.InAppEnabled, &prefs.EmailEnabled,
		&prefs.BudgetAlerts, &prefs.WeeklySummary, &prefs.CreatedAt, &prefs.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("get preferences: %w", err)
	}
	return &prefs, nil
}

func (s *Store) UpdatePreferences(ctx context.Context, userID uuid.UUID, update domain.PreferencesUpdate) (*domain.Preferences, error) {
	current, err := s.GetPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}

	inApp := current.InAppEnabled
	if update.InAppEnabled != nil {
		inApp = *update.InAppEnabled
	}
	email := current.EmailEnabled
	if update.EmailEnabled != nil {
		email = *update.EmailEnabled
	}
	budget := current.BudgetAlerts
	if update.BudgetAlerts != nil {
		budget = *update.BudgetAlerts
	}
	weekly := current.WeeklySummary
	if update.WeeklySummary != nil {
		weekly = *update.WeeklySummary
	}

	now := time.Now().UTC()
	query := `
		UPDATE notification_preferences
		SET in_app_enabled = $1, email_enabled = $2, budget_alerts = $3, weekly_summary = $4, updated_at = $5
		WHERE user_id = $6
		RETURNING user_id, in_app_enabled, email_enabled, budget_alerts, weekly_summary, created_at, updated_at
	`
	row := s.pool.QueryRow(ctx, query, inApp, email, budget, weekly, now, userID)

	var prefs domain.Preferences
	if err := row.Scan(
		&prefs.UserID, &prefs.InAppEnabled, &prefs.EmailEnabled,
		&prefs.BudgetAlerts, &prefs.WeeklySummary, &prefs.CreatedAt, &prefs.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("update preferences: %w", err)
	}
	return &prefs, nil
}

func (s *Store) CreateNotification(ctx context.Context, n *domain.Notification) error {
	query := `
		INSERT INTO notifications (id, user_id, type, title, body, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := s.pool.Exec(ctx, query, n.ID, n.UserID, n.Type, n.Title, n.Body, n.Metadata, n.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	return nil
}

func (s *Store) ListNotifications(ctx context.Context, userID uuid.UUID, filter domain.ListFilter) ([]domain.Notification, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, user_id, type, title, body, metadata, is_read, created_at, read_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := s.pool.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	var items []domain.Notification
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Type, &n.Title, &n.Body, &n.Metadata, &n.IsRead, &n.CreatedAt, &n.ReadAt); err != nil {
			return nil, 0, err
		}
		items = append(items, n)
	}
	return items, total, rows.Err()
}

func (s *Store) MarkRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	now := time.Now().UTC()
	tag, err := s.pool.Exec(ctx, `
		UPDATE notifications SET is_read = true, read_at = $1
		WHERE id = $2 AND user_id = $3 AND is_read = false
	`, now, notificationID, userID)
	if err != nil {
		return fmt.Errorf("mark read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) CreateDeliveryLog(ctx context.Context, notificationID, userID uuid.UUID, channel string, status string, errMsg *string) error {
	now := time.Now().UTC()
	var sentAt *time.Time
	if status == "sent" {
		sentAt = &now
	}
	query := `
		INSERT INTO delivery_log (id, notification_id, user_id, channel, status, error_message, sent_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := s.pool.Exec(ctx, query, uuid.New(), notificationID, userID, channel, status, errMsg, sentAt)
	return err
}

func (s *Store) GetNotification(ctx context.Context, userID, id uuid.UUID) (*domain.Notification, error) {
	query := `
		SELECT id, user_id, type, title, body, metadata, is_read, created_at, read_at
		FROM notifications WHERE id = $1 AND user_id = $2
	`
	row := s.pool.QueryRow(ctx, query, id, userID)
	var n domain.Notification
	if err := row.Scan(&n.ID, &n.UserID, &n.Type, &n.Title, &n.Body, &n.Metadata, &n.IsRead, &n.CreatedAt, &n.ReadAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &n, nil
}
