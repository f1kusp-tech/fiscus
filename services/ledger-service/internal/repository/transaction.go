package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/ledger-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateTransaction(ctx context.Context, tx *domain.Transaction, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, dbTx pgx.Tx) error {
		account, err := s.GetAccountForUpdate(ctx, dbTx, tx.UserID, tx.AccountID)
		if err != nil {
			return err
		}

		if err := s.insertTransaction(ctx, dbTx, tx); err != nil {
			return err
		}

		delta := domain.BalanceDelta(account.Type, tx.Type, tx.Amount, false)
		if err := s.UpdateAccountBalance(ctx, dbTx, account.ID, delta); err != nil {
			return err
		}

		return s.emitTransactionCreated(ctx, dbTx, tx, correlationID)
	})
}

func (s *Store) CreateTransfer(ctx context.Context, fromTx, toTx *domain.Transaction, pairID uuid.UUID, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, dbTx pgx.Tx) error {
		fromAccount, err := s.GetAccountForUpdate(ctx, dbTx, fromTx.UserID, fromTx.AccountID)
		if err != nil {
			return err
		}
		toAccount, err := s.GetAccountForUpdate(ctx, dbTx, toTx.UserID, toTx.AccountID)
		if err != nil {
			return err
		}

		if fromAccount.Currency != toAccount.Currency {
			return fmt.Errorf("%w: accounts must share currency", domain.ErrBusinessRule)
		}

		if err := s.insertTransaction(ctx, dbTx, fromTx); err != nil {
			return err
		}
		if err := s.insertTransaction(ctx, dbTx, toTx); err != nil {
			return err
		}

		fromDelta := domain.BalanceDelta(fromAccount.Type, domain.TransactionTransfer, fromTx.Amount, true)
		toDelta := domain.BalanceDelta(toAccount.Type, domain.TransactionTransfer, toTx.Amount, false)

		if err := s.UpdateAccountBalance(ctx, dbTx, fromAccount.ID, fromDelta); err != nil {
			return err
		}
		if err := s.UpdateAccountBalance(ctx, dbTx, toAccount.ID, toDelta); err != nil {
			return err
		}

		if err := s.emitTransactionCreated(ctx, dbTx, fromTx, correlationID); err != nil {
			return err
		}
		if err := s.emitTransactionCreated(ctx, dbTx, toTx, correlationID); err != nil {
			return err
		}

		envelope, err := events.NewEnvelope(events.TypeTransferCompleted, "ledger-service", fromTx.UserID, correlationID, events.TransferPayload{
			TransferPairID:    pairID,
			UserID:            fromTx.UserID,
			FromAccountID:     fromTx.AccountID,
			ToAccountID:       toTx.AccountID,
			Amount:            fromTx.Amount,
			Currency:          fromTx.Currency,
			FromTransactionID: fromTx.ID,
			ToTransactionID:   toTx.ID,
			TransactionDate:   fromTx.TransactionDate.Format("2006-01-02"),
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, dbTx, envelope)
	})
}

func (s *Store) ListTransactions(ctx context.Context, userID uuid.UUID, filter domain.TransactionFilter) ([]domain.Transaction, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	args := []any{userID}
	where := "user_id = $1 AND deleted_at IS NULL"

	argPos := 2
	if filter.AccountID != nil {
		where += fmt.Sprintf(" AND account_id = $%d", argPos)
		args = append(args, *filter.AccountID)
		argPos++
	}
	if filter.From != nil {
		where += fmt.Sprintf(" AND transaction_date >= $%d", argPos)
		args = append(args, *filter.From)
		argPos++
	}
	if filter.To != nil {
		where += fmt.Sprintf(" AND transaction_date <= $%d", argPos)
		args = append(args, *filter.To)
		argPos++
	}

	countQuery := "SELECT COUNT(*) FROM transactions WHERE " + where
	var total int
	if err := s.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count transactions: %w", err)
	}

	listQuery := fmt.Sprintf(`
		SELECT id, user_id, account_id, category_id, type, amount, currency, description, notes, transaction_date, transfer_pair_id, created_at, updated_at
		FROM transactions
		WHERE %s
		ORDER BY transaction_date DESC, created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argPos, argPos+1)
	args = append(args, limit, offset)

	rows, err := s.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	items, err := scanTransactions(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) GetTransaction(ctx context.Context, userID, transactionID uuid.UUID) (*domain.Transaction, error) {
	query := `
		SELECT id, user_id, account_id, category_id, type, amount, currency, description, notes, transaction_date, transfer_pair_id, created_at, updated_at
		FROM transactions
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
	`
	row := s.pool.QueryRow(ctx, query, transactionID, userID)
	return scanTransaction(row)
}

func (s *Store) GetTransactionForUpdate(ctx context.Context, tx pgx.Tx, userID, transactionID uuid.UUID) (*domain.Transaction, error) {
	query := `
		SELECT id, user_id, account_id, category_id, type, amount, currency, description, notes, transaction_date, transfer_pair_id, created_at, updated_at
		FROM transactions
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
		FOR UPDATE
	`
	row := tx.QueryRow(ctx, query, transactionID, userID)
	return scanTransaction(row)
}

func (s *Store) UpdateTransaction(ctx context.Context, userID, transactionID uuid.UUID, updated *domain.Transaction, previous *domain.Transaction, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, dbTx pgx.Tx) error {
		oldAccount, err := s.GetAccountForUpdate(ctx, dbTx, userID, previous.AccountID)
		if err != nil {
			return err
		}

		reverseDelta := -domain.BalanceDelta(oldAccount.Type, previous.Type, previous.Amount, previous.Type == domain.TransactionTransfer && previous.TransferPairID != nil)
		if err := s.UpdateAccountBalance(ctx, dbTx, oldAccount.ID, reverseDelta); err != nil {
			return err
		}

		newAccountID := updated.AccountID
		newAccount, err := s.GetAccountForUpdate(ctx, dbTx, userID, newAccountID)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		query := `
			UPDATE transactions
			SET account_id = $1, category_id = $2, type = $3, amount = $4, currency = $5,
			    description = $6, notes = $7, transaction_date = $8, updated_at = $9
			WHERE id = $10 AND user_id = $11 AND deleted_at IS NULL
		`
		tag, err := dbTx.Exec(ctx, query,
			updated.AccountID, updated.CategoryID, updated.Type, updated.Amount, updated.Currency,
			updated.Description, updated.Notes, updated.TransactionDate, now,
			transactionID, userID,
		)
		if err != nil {
			return fmt.Errorf("update transaction: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		updated.UpdatedAt = now

		isTransferOut := updated.Type == domain.TransactionTransfer && previous.TransferPairID != nil
		applyDelta := domain.BalanceDelta(newAccount.Type, updated.Type, updated.Amount, isTransferOut)
		if err := s.UpdateAccountBalance(ctx, dbTx, newAccount.ID, applyDelta); err != nil {
			return err
		}

		var prevCategoryID *uuid.UUID
		if previous.CategoryID != nil {
			prevCategoryID = previous.CategoryID
		}
		prevAmount := previous.Amount
		prevAccountID := previous.AccountID
		prevType := string(previous.Type)

		envelope, err := events.NewEnvelope(events.TypeTransactionUpdated, "ledger-service", userID, correlationID, events.TransactionPayload{
			TransactionID:      updated.ID,
			UserID:             userID,
			AccountID:          updated.AccountID,
			CategoryID:         updated.CategoryID,
			Type:               string(updated.Type),
			Amount:             updated.Amount,
			Currency:           updated.Currency,
			Description:        updated.Description,
			TransactionDate:    updated.TransactionDate.Format("2006-01-02"),
			PreviousAmount:     &prevAmount,
			PreviousCategoryID: prevCategoryID,
			PreviousAccountID:  &prevAccountID,
			PreviousType:       &prevType,
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, dbTx, envelope)
	})
}

func (s *Store) DeleteTransaction(ctx context.Context, userID, transactionID uuid.UUID, correlationID uuid.UUID) error {
	return s.RunInTx(ctx, func(ctx context.Context, dbTx pgx.Tx) error {
		current, err := s.GetTransactionForUpdate(ctx, dbTx, userID, transactionID)
		if err != nil {
			return err
		}

		account, err := s.GetAccountForUpdate(ctx, dbTx, userID, current.AccountID)
		if err != nil {
			return err
		}

		isTransferOut := current.Type == domain.TransactionTransfer && current.TransferPairID != nil
		reverseDelta := -domain.BalanceDelta(account.Type, current.Type, current.Amount, isTransferOut)
		if err := s.UpdateAccountBalance(ctx, dbTx, account.ID, reverseDelta); err != nil {
			return err
		}

		now := time.Now().UTC()
		tag, err := dbTx.Exec(ctx, `
			UPDATE transactions SET deleted_at = $1, updated_at = $1
			WHERE id = $2 AND user_id = $3 AND deleted_at IS NULL
		`, now, transactionID, userID)
		if err != nil {
			return fmt.Errorf("delete transaction: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}

		envelope, err := events.NewEnvelope(events.TypeTransactionDeleted, "ledger-service", userID, correlationID, events.TransactionPayload{
			TransactionID:   current.ID,
			UserID:          userID,
			AccountID:       current.AccountID,
			CategoryID:      current.CategoryID,
			Type:            string(current.Type),
			Amount:          current.Amount,
			Currency:        current.Currency,
			TransactionDate: current.TransactionDate.Format("2006-01-02"),
		})
		if err != nil {
			return err
		}
		return insertOutbox(ctx, dbTx, envelope)
	})
}

func (s *Store) insertTransaction(ctx context.Context, tx pgx.Tx, item *domain.Transaction) error {
	query := `
		INSERT INTO transactions (id, user_id, account_id, category_id, type, amount, currency, description, notes, transaction_date, transfer_pair_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`
	_, err := tx.Exec(ctx, query,
		item.ID, item.UserID, item.AccountID, item.CategoryID, item.Type, item.Amount, item.Currency,
		item.Description, item.Notes, item.TransactionDate, item.TransferPairID, item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}
	return nil
}

func (s *Store) emitTransactionCreated(ctx context.Context, tx pgx.Tx, item *domain.Transaction, correlationID uuid.UUID) error {
	envelope, err := events.NewEnvelope(events.TypeTransactionCreated, "ledger-service", item.UserID, correlationID, events.TransactionPayload{
		TransactionID:   item.ID,
		UserID:          item.UserID,
		AccountID:       item.AccountID,
		CategoryID:      item.CategoryID,
		Type:            string(item.Type),
		Amount:          item.Amount,
		Currency:        item.Currency,
		Description:     item.Description,
		TransactionDate: item.TransactionDate.Format("2006-01-02"),
	})
	if err != nil {
		return err
	}
	return insertOutbox(ctx, tx, envelope)
}

func scanTransaction(row pgx.Row) (*domain.Transaction, error) {
	var item domain.Transaction
	if err := row.Scan(
		&item.ID, &item.UserID, &item.AccountID, &item.CategoryID, &item.Type, &item.Amount, &item.Currency,
		&item.Description, &item.Notes, &item.TransactionDate, &item.TransferPairID, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan transaction: %w", err)
	}
	return &item, nil
}

func scanTransactions(rows pgx.Rows) ([]domain.Transaction, error) {
	var items []domain.Transaction
	for rows.Next() {
		var item domain.Transaction
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.AccountID, &item.CategoryID, &item.Type, &item.Amount, &item.Currency,
			&item.Description, &item.Notes, &item.TransactionDate, &item.TransferPairID, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transaction row: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
