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

func (s *Store) CreateAccount(ctx context.Context, account *domain.Account, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		query := `
			INSERT INTO accounts (id, user_id, name, type, currency, initial_balance, current_balance, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`
		_, err := tx.Exec(ctx, query,
			account.ID, account.UserID, account.Name, account.Type, account.Currency,
			account.InitialBalance, account.CurrentBalance, account.CreatedAt, account.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert account: %w", err)
		}

		envelope, err := events.NewEnvelope(events.TypeAccountCreated, "ledger-service", account.UserID, correlationID, events.AccountPayload{
			AccountID:      account.ID,
			UserID:         account.UserID,
			Name:           account.Name,
			Type:           string(account.Type),
			Currency:       account.Currency,
			InitialBalance: account.InitialBalance,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func (s *Store) ListAccounts(ctx context.Context, userID uuid.UUID) ([]domain.Account, error) {
	query := `
		SELECT id, user_id, name, type, currency, initial_balance, current_balance, is_archived, created_at, updated_at
		FROM accounts
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC
	`
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	return scanAccounts(rows)
}

func (s *Store) GetAccount(ctx context.Context, userID, accountID uuid.UUID) (*domain.Account, error) {
	query := `
		SELECT id, user_id, name, type, currency, initial_balance, current_balance, is_archived, created_at, updated_at
		FROM accounts
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := s.pool.QueryRow(ctx, query, accountID, userID)
	return scanAccount(row)
}

func (s *Store) GetAccountForUpdate(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID) (*domain.Account, error) {
	query := `
		SELECT id, user_id, name, type, currency, initial_balance, current_balance, is_archived, created_at, updated_at
		FROM accounts
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		FOR UPDATE
	`
	row := tx.QueryRow(ctx, query, accountID, userID)
	return scanAccount(row)
}

func (s *Store) UpdateAccount(ctx context.Context, userID uuid.UUID, accountID uuid.UUID, input domain.UpdateAccountInput, correlationID uuid.UUID) (*domain.Account, error) {
	var updated domain.Account

	err := s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, err := s.GetAccountForUpdate(ctx, tx, userID, accountID)
		if err != nil {
			return err
		}

		name := current.Name
		if input.Name != nil {
			name = strings.TrimSpace(*input.Name)
		}
		isArchived := current.IsArchived
		if input.IsArchived != nil {
			isArchived = *input.IsArchived
		}

		now := time.Now().UTC()
		query := `
			UPDATE accounts
			SET name = $1, is_archived = $2, updated_at = $3
			WHERE id = $4 AND user_id = $5 AND deleted_at IS NULL
			RETURNING id, user_id, name, type, currency, initial_balance, current_balance, is_archived, created_at, updated_at
		`
		row := tx.QueryRow(ctx, query, name, isArchived, now, accountID, userID)
		acc, err := scanAccount(row)
		if err != nil {
			return err
		}
		updated = *acc

		envelope, err := events.NewEnvelope(events.TypeAccountUpdated, "ledger-service", userID, correlationID, events.AccountPayload{
			AccountID:  accountID,
			UserID:     userID,
			Name:       updated.Name,
			IsArchived: updated.IsArchived,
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

func (s *Store) DeleteAccount(ctx context.Context, userID, accountID uuid.UUID, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.GetAccountForUpdate(ctx, tx, userID, accountID); err != nil {
			return err
		}

		now := time.Now().UTC()
		query := `
			UPDATE accounts
			SET is_archived = true, deleted_at = $1, updated_at = $1
			WHERE id = $2 AND user_id = $3 AND deleted_at IS NULL
		`
		tag, err := tx.Exec(ctx, query, now, accountID, userID)
		if err != nil {
			return fmt.Errorf("delete account: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}

		envelope, err := events.NewEnvelope(events.TypeAccountDeleted, "ledger-service", userID, correlationID, events.AccountPayload{
			AccountID: accountID,
			UserID:    userID,
			DeletedAt: &now,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, tx, envelope)
	})
}

func (s *Store) UpdateAccountBalance(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, delta int64) error {
	query := `
		UPDATE accounts
		SET current_balance = current_balance + $1, updated_at = $2
		WHERE id = $3 AND deleted_at IS NULL
	`
	_, err := tx.Exec(ctx, query, delta, time.Now().UTC(), accountID)
	if err != nil {
		return fmt.Errorf("update balance: %w", err)
	}
	return nil
}

func scanAccount(row pgx.Row) (*domain.Account, error) {
	var account domain.Account
	if err := row.Scan(
		&account.ID, &account.UserID, &account.Name, &account.Type, &account.Currency,
		&account.InitialBalance, &account.CurrentBalance, &account.IsArchived,
		&account.CreatedAt, &account.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan account: %w", err)
	}
	return &account, nil
}

func scanAccounts(rows pgx.Rows) ([]domain.Account, error) {
	var accounts []domain.Account
	for rows.Next() {
		var account domain.Account
		if err := rows.Scan(
			&account.ID, &account.UserID, &account.Name, &account.Type, &account.Currency,
			&account.InitialBalance, &account.CurrentBalance, &account.IsArchived,
			&account.CreatedAt, &account.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan account row: %w", err)
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}
