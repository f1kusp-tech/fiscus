package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/processed"
	"github.com/fiscus/fiscus/services/user-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresProfileRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresProfileRepository(pool *pgxpool.Pool) *PostgresProfileRepository {
	return &PostgresProfileRepository{pool: pool}
}

func (r *PostgresProfileRepository) Create(ctx context.Context, profile *domain.Profile) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	profileQuery := `
		INSERT INTO profiles (user_id, display_name, avatar_url, timezone, default_currency, locale, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id) DO NOTHING
	`
	_, err = tx.Exec(ctx, profileQuery,
		profile.UserID, profile.DisplayName, profile.AvatarURL,
		profile.Timezone, profile.DefaultCurrency, profile.Locale,
		profile.CreatedAt, profile.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert profile: %w", err)
	}

	settingsQuery := `
		INSERT INTO user_settings (user_id)
		VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
	`
	if _, err = tx.Exec(ctx, settingsQuery, profile.UserID); err != nil {
		return fmt.Errorf("insert settings: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *PostgresProfileRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Profile, error) {
	query := `
		SELECT user_id, display_name, avatar_url, timezone, default_currency, locale, created_at, updated_at
		FROM profiles
		WHERE user_id = $1 AND deleted_at IS NULL
	`
	row := r.pool.QueryRow(ctx, query, userID)

	var profile domain.Profile
	if err := row.Scan(
		&profile.UserID, &profile.DisplayName, &profile.AvatarURL,
		&profile.Timezone, &profile.DefaultCurrency, &profile.Locale,
		&profile.CreatedAt, &profile.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get profile: %w", err)
	}
	return &profile, nil
}

func (r *PostgresProfileRepository) Update(ctx context.Context, userID uuid.UUID, update domain.ProfileUpdate) (*domain.Profile, error) {
	current, err := r.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	displayName := current.DisplayName
	if update.DisplayName != nil {
		displayName = update.DisplayName
	}
	timezone := current.Timezone
	if update.Timezone != nil {
		timezone = strings.TrimSpace(*update.Timezone)
	}
	currency := current.DefaultCurrency
	if update.DefaultCurrency != nil {
		currency = strings.ToUpper(strings.TrimSpace(*update.DefaultCurrency))
	}
	locale := current.Locale
	if update.Locale != nil {
		locale = strings.TrimSpace(*update.Locale)
	}

	now := time.Now().UTC()
	query := `
		UPDATE profiles
		SET display_name = $1, timezone = $2, default_currency = $3, locale = $4, updated_at = $5
		WHERE user_id = $6 AND deleted_at IS NULL
		RETURNING user_id, display_name, avatar_url, timezone, default_currency, locale, created_at, updated_at
	`
	row := r.pool.QueryRow(ctx, query, displayName, timezone, currency, locale, now, userID)

	var profile domain.Profile
	if err := row.Scan(
		&profile.UserID, &profile.DisplayName, &profile.AvatarURL,
		&profile.Timezone, &profile.DefaultCurrency, &profile.Locale,
		&profile.CreatedAt, &profile.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update profile: %w", err)
	}
	return &profile, nil
}

type PostgresEventRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresEventRepository(pool *pgxpool.Pool) *PostgresEventRepository {
	return &PostgresEventRepository{pool: pool}
}

func (r *PostgresEventRepository) IsProcessed(ctx context.Context, eventID uuid.UUID) (bool, error) {
	return processed.IsProcessed(ctx, r.pool, eventID)
}

func (r *PostgresEventRepository) Finish(ctx context.Context, eventID uuid.UUID, eventType string) error {
	return processed.Mark(ctx, r.pool, eventID, eventType)
}

func (r *PostgresEventRepository) MarkProcessed(ctx context.Context, eventID uuid.UUID, eventType string) (bool, error) {
	query := `
		INSERT INTO processed_events (event_id, event_type)
		VALUES ($1, $2)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING event_id
	`
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, query, eventID, eventType).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mark processed: %w", err)
	}
	return true, nil
}
