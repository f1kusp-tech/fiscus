package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/ledger-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateCategory(ctx context.Context, category *domain.Category, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		query := `
			INSERT INTO categories (id, user_id, parent_id, name, type, icon, color, is_system, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`
		_, err := tx.Exec(ctx, query,
			category.ID, category.UserID, category.ParentID, category.Name, category.Type,
			category.Icon, category.Color, category.IsSystem, category.CreatedAt, category.UpdatedAt,
		)
		if err != nil {
			if strings.Contains(err.Error(), "idx_categories_user_name_active") {
				return domain.ErrConflict
			}
			return fmt.Errorf("insert category: %w", err)
		}

		envelope, err := events.NewEnvelope(events.TypeCategoryCreated, "ledger-service", category.UserID, correlationID, events.CategoryPayload{
			CategoryID: category.ID,
			UserID:     category.UserID,
			ParentID:   category.ParentID,
			Name:       category.Name,
			Type:       string(category.Type),
			Icon:       category.Icon,
			Color:      category.Color,
			IsSystem:   category.IsSystem,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func (s *Store) SeedDefaultCategories(ctx context.Context, userID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		now := time.Now().UTC()
		for _, item := range domain.DefaultCategories {
			icon := item.Icon
			color := item.Color
			category := &domain.Category{
				ID:        uuid.New(),
				UserID:    userID,
				Name:      item.Name,
				Type:      item.Type,
				Icon:      &icon,
				Color:     &color,
				IsSystem:  true,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := s.insertCategoryOnConflictIgnore(ctx, tx, category); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) insertCategoryOnConflictIgnore(ctx context.Context, tx pgx.Tx, category *domain.Category) error {
	// Explicit casts avoid PostgreSQL error 42P08 when $4 is used both as name and in LOWER($4).
	query := `
		INSERT INTO categories (id, user_id, parent_id, name, type, icon, color, is_system, created_at, updated_at)
		SELECT $1, $2, $3, $4::varchar, $5::category_type, $6, $7, $8, $9, $10
		WHERE NOT EXISTS (
			SELECT 1 FROM categories
			WHERE user_id = $2
			  AND LOWER(name) = LOWER($4::text)
			  AND type = $5::category_type
			  AND deleted_at IS NULL
			  AND parent_id IS NULL
		)
	`
	_, err := tx.Exec(ctx, query,
		category.ID, category.UserID, category.ParentID, category.Name, category.Type,
		category.Icon, category.Color, category.IsSystem, category.CreatedAt, category.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert category %q: %w", category.Name, err)
	}
	return nil
}

func (s *Store) ListCategories(ctx context.Context, userID uuid.UUID) ([]domain.Category, error) {
	query := `
		SELECT id, user_id, parent_id, name, type, icon, color, is_system, created_at, updated_at
		FROM categories
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY type ASC, name ASC
	`
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	return scanCategories(rows)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) GetCategory(ctx context.Context, userID, categoryID uuid.UUID) (*domain.Category, error) {
	return s.getCategory(ctx, s.pool, userID, categoryID)
}

func (s *Store) getCategory(ctx context.Context, q querier, userID, categoryID uuid.UUID) (*domain.Category, error) {
	query := `
		SELECT id, user_id, parent_id, name, type, icon, color, is_system, created_at, updated_at
		FROM categories
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := q.QueryRow(ctx, query, categoryID, userID)
	return scanCategory(row)
}

func (s *Store) UpdateCategory(ctx context.Context, userID, categoryID uuid.UUID, input domain.UpdateCategoryInput, correlationID uuid.UUID) (*domain.Category, error) {
	var updated domain.Category

	err := s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.getCategory(ctx, tx, userID, categoryID)
		if err != nil {
			return err
		}

		name := current.Name
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		icon := current.Icon
		if input.Icon != nil {
			icon = input.Icon
		}
		color := current.Color
		if input.Color != nil {
			color = input.Color
		}

		now := time.Now().UTC()
		query := `
			UPDATE categories
			SET name = $1, icon = $2, color = $3, updated_at = $4
			WHERE id = $5 AND user_id = $6 AND deleted_at IS NULL
			RETURNING id, user_id, parent_id, name, type, icon, color, is_system, created_at, updated_at
		`
		row := tx.QueryRow(ctx, query, name, icon, color, now, categoryID, userID)
		cat, err := scanCategory(row)
		if err != nil {
			return err
		}
		updated = *cat

		envelope, err := events.NewEnvelope(events.TypeCategoryUpdated, "ledger-service", userID, correlationID, events.CategoryPayload{
			CategoryID: categoryID,
			UserID:     userID,
			Name:       updated.Name,
			Type:       string(updated.Type),
			Icon:       updated.Icon,
			Color:      updated.Color,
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

func (s *Store) DeleteCategory(ctx context.Context, userID, categoryID uuid.UUID, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.getCategory(ctx, tx, userID, categoryID); err != nil {
			return err
		}

		var count int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM transactions
			WHERE category_id = $1 AND deleted_at IS NULL
		`, categoryID).Scan(&count); err != nil {
			return fmt.Errorf("count transactions: %w", err)
		}
		if count > 0 {
			return domain.ErrConflict
		}

		now := time.Now().UTC()
		tag, err := tx.Exec(ctx, `
			UPDATE categories SET deleted_at = $1, updated_at = $1
			WHERE id = $2 AND user_id = $3 AND deleted_at IS NULL
		`, now, categoryID, userID)
		if err != nil {
			return fmt.Errorf("delete category: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}

		envelope, err := events.NewEnvelope(events.TypeCategoryDeleted, "ledger-service", userID, correlationID, events.CategoryPayload{
			CategoryID: categoryID,
			UserID:     userID,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func scanCategory(row pgx.Row) (*domain.Category, error) {
	var category domain.Category
	if err := row.Scan(
		&category.ID, &category.UserID, &category.ParentID, &category.Name, &category.Type,
		&category.Icon, &category.Color, &category.IsSystem, &category.CreatedAt, &category.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan category: %w", err)
	}
	return &category, nil
}

func scanCategories(rows pgx.Rows) ([]domain.Category, error) {
	var categories []domain.Category
	for rows.Next() {
		var category domain.Category
		if err := rows.Scan(
			&category.ID, &category.UserID, &category.ParentID, &category.Name, &category.Type,
			&category.Icon, &category.Color, &category.IsSystem, &category.CreatedAt, &category.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan category row: %w", err)
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}
