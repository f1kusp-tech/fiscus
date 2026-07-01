package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/pkg/processed"
	"github.com/fiscus/fiscus/services/analytics-service/internal/domain"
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

func (s *Store) HandleAccountCreated(ctx context.Context, payload events.AccountPayload) error {
	query := `
		INSERT INTO accounts (account_id, user_id, account_type, currency, current_balance, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (account_id) DO UPDATE SET
			account_type = EXCLUDED.account_type,
			currency = EXCLUDED.currency,
			updated_at = EXCLUDED.updated_at
	`
	now := time.Now().UTC()
	balance := payload.InitialBalance
	_, err := s.pool.Exec(ctx, query, payload.AccountID, payload.UserID, payload.Type, payload.Currency, balance, now)
	if err != nil {
		return err
	}

	today := time.Now().UTC()
	return s.upsertBalanceSnapshot(ctx, payload.UserID, payload.AccountID, today, balance, payload.Currency)
}

func (s *Store) ApplyTransactionDelta(ctx context.Context, delta domain.TransactionDelta, reverse bool) error {
	if delta.Type == "transfer" {
		return nil
	}

	amount := delta.Amount
	if reverse {
		amount = -amount
	}

	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if delta.Type == "income" || delta.Type == "expense" {
			if err := s.addCashflow(ctx, tx, delta, amount); err != nil {
				return err
			}
		}

		if delta.Type == "expense" && delta.CategoryID != nil && amount != 0 {
			if err := s.addCategorySpending(ctx, tx, delta, amount); err != nil {
				return err
			}
		}

		accountType, err := s.getAccountType(ctx, tx, delta.AccountID)
		if err != nil {
			return err
		}

		balDelta := domain.BalanceDelta(accountType, delta.Type, delta.Amount, false)
		if reverse {
			balDelta = -balDelta
		}

		if balDelta != 0 {
			if err := s.updateAccountBalance(ctx, tx, delta, balDelta); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) RunInTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) addCashflow(ctx context.Context, tx pgx.Tx, delta domain.TransactionDelta, amount int64) error {
	userID, err := uuid.Parse(delta.UserID)
	if err != nil {
		return err
	}
	date := delta.TransactionDate
	year := int16(date.Year())
	month := int16(date.Month())

	var incomeDelta, expenseDelta int64
	if delta.Type == "income" {
		incomeDelta = amount
	} else if delta.Type == "expense" {
		expenseDelta = amount
	}

	now := time.Now().UTC()

	monthlyQuery := `
		INSERT INTO monthly_summaries (user_id, year, month, currency, total_income, total_expense, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id, year, month, currency) DO UPDATE SET
			total_income = monthly_summaries.total_income + EXCLUDED.total_income,
			total_expense = monthly_summaries.total_expense + EXCLUDED.total_expense,
			updated_at = EXCLUDED.updated_at
	`
	if _, err := tx.Exec(ctx, monthlyQuery, userID, year, month, delta.Currency, incomeDelta, expenseDelta, now); err != nil {
		return err
	}

	dailyQuery := `
		INSERT INTO daily_summaries (user_id, summary_date, currency, total_income, total_expense, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, summary_date, currency) DO UPDATE SET
			total_income = daily_summaries.total_income + EXCLUDED.total_income,
			total_expense = daily_summaries.total_expense + EXCLUDED.total_expense,
			updated_at = EXCLUDED.updated_at
	`
	_, err = tx.Exec(ctx, dailyQuery, userID, date, delta.Currency, incomeDelta, expenseDelta, now)
	return err
}

func (s *Store) addCategorySpending(ctx context.Context, tx pgx.Tx, delta domain.TransactionDelta, amount int64) error {
	userID, err := uuid.Parse(delta.UserID)
	if err != nil {
		return err
	}
	categoryID, err := uuid.Parse(*delta.CategoryID)
	if err != nil {
		return err
	}

	start := time.Date(delta.TransactionDate.Year(), delta.TransactionDate.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	now := time.Now().UTC()

	query := `
		INSERT INTO category_spending (user_id, category_id, period_start, period_end, currency, amount, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id, category_id, period_start, currency) DO UPDATE SET
			amount = GREATEST(0, category_spending.amount + EXCLUDED.amount),
			updated_at = EXCLUDED.updated_at
	`
	_, err = tx.Exec(ctx, query, userID, categoryID, start, end, delta.Currency, amount, now)
	return err
}

func (s *Store) getAccountType(ctx context.Context, tx pgx.Tx, accountID string) (string, error) {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return "", err
	}
	var accountType string
	err = tx.QueryRow(ctx, `SELECT account_type FROM accounts WHERE account_id = $1`, id).Scan(&accountType)
	if err == pgx.ErrNoRows {
		return "checking", nil
	}
	return accountType, err
}

func (s *Store) updateAccountBalance(ctx context.Context, tx pgx.Tx, delta domain.TransactionDelta, balDelta int64) error {
	accountID, err := uuid.Parse(delta.AccountID)
	if err != nil {
		return err
	}
	userID, err := uuid.Parse(delta.UserID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	updateQuery := `
		UPDATE accounts SET current_balance = current_balance + $1, updated_at = $2
		WHERE account_id = $3
		RETURNING current_balance
	`
	var balance int64
	if err := tx.QueryRow(ctx, updateQuery, balDelta, now, accountID).Scan(&balance); err != nil {
		return err
	}

	return s.upsertBalanceSnapshotTx(ctx, tx, userID, accountID, delta.TransactionDate, balance, delta.Currency)
}

func (s *Store) upsertBalanceSnapshot(ctx context.Context, userID, accountID uuid.UUID, date time.Time, balance int64, currency string) error {
	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		return s.upsertBalanceSnapshotTx(ctx, tx, userID, accountID, date, balance, currency)
	})
}

func (s *Store) upsertBalanceSnapshotTx(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID, date time.Time, balance int64, currency string) error {
	now := time.Now().UTC()
	query := `
		INSERT INTO account_balance_snapshots (user_id, account_id, snapshot_date, balance, currency, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (account_id, snapshot_date) DO UPDATE SET
			balance = EXCLUDED.balance,
			updated_at = EXCLUDED.updated_at
	`
	_, err := tx.Exec(ctx, query, userID, accountID, date, balance, currency, now)
	return err
}

func (s *Store) GetDashboard(ctx context.Context, userID uuid.UUID, currency string) (*domain.Dashboard, error) {
	now := time.Now().UTC()
	year := int16(now.Year())
	month := int16(now.Month())

	query := `
		SELECT COALESCE(total_income, 0), COALESCE(total_expense, 0)
		FROM monthly_summaries
		WHERE user_id = $1 AND year = $2 AND month = $3 AND currency = $4
	`
	var income, expense int64
	err := s.pool.QueryRow(ctx, query, userID, year, month, currency).Scan(&income, &expense)
	if err == pgx.ErrNoRows {
		income, expense = 0, 0
	} else if err != nil {
		return nil, err
	}

	return &domain.Dashboard{
		Currency:     currency,
		TotalIncome:  income,
		TotalExpense: expense,
		Net:          income - expense,
		Month:        int(month),
		Year:         int(year),
	}, nil
}

func (s *Store) GetCashflow(ctx context.Context, userID uuid.UUID, from, to time.Time, currency, granularity string) ([]domain.CashflowPoint, error) {
	if granularity == "month" {
		return s.cashflowMonthly(ctx, userID, from, to, currency)
	}
	return s.cashflowDaily(ctx, userID, from, to, currency)
}

func (s *Store) cashflowDaily(ctx context.Context, userID uuid.UUID, from, to time.Time, currency string) ([]domain.CashflowPoint, error) {
	query := `
		SELECT summary_date, total_income, total_expense
		FROM daily_summaries
		WHERE user_id = $1 AND currency = $2 AND summary_date >= $3 AND summary_date <= $4
		ORDER BY summary_date ASC
	`
	rows, err := s.pool.Query(ctx, query, userID, currency, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []domain.CashflowPoint
	for rows.Next() {
		var date time.Time
		var income, expense int64
		if err := rows.Scan(&date, &income, &expense); err != nil {
			return nil, err
		}
		points = append(points, domain.CashflowPoint{
			Date:    date.Format("2006-01-02"),
			Income:  income,
			Expense: expense,
			Net:     income - expense,
		})
	}
	return points, rows.Err()
}

func (s *Store) cashflowMonthly(ctx context.Context, userID uuid.UUID, from, to time.Time, currency string) ([]domain.CashflowPoint, error) {
	query := `
		SELECT year, month, total_income, total_expense
		FROM monthly_summaries
		WHERE user_id = $1 AND currency = $2
		  AND make_date(year, month, 1) >= date_trunc('month', $3::date)
		  AND make_date(year, month, 1) <= date_trunc('month', $4::date)
		ORDER BY year ASC, month ASC
	`
	rows, err := s.pool.Query(ctx, query, userID, currency, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []domain.CashflowPoint
	for rows.Next() {
		var year, month int16
		var income, expense int64
		if err := rows.Scan(&year, &month, &income, &expense); err != nil {
			return nil, err
		}
		points = append(points, domain.CashflowPoint{
			Date:    fmt.Sprintf("%04d-%02d-01", year, month),
			Income:  income,
			Expense: expense,
			Net:     income - expense,
		})
	}
	return points, rows.Err()
}

func (s *Store) GetCategorySpending(ctx context.Context, userID uuid.UUID, from, to time.Time, currency string) ([]domain.CategoryPoint, error) {
	query := `
		SELECT category_id, SUM(amount) as total
		FROM category_spending
		WHERE user_id = $1 AND currency = $2
		  AND period_start >= date_trunc('month', $3::date)
		  AND period_end <= date_trunc('month', $4::date) + interval '1 month' - interval '1 day'
		GROUP BY category_id
		ORDER BY total DESC
	`
	rows, err := s.pool.Query(ctx, query, userID, currency, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []domain.CategoryPoint
	for rows.Next() {
		var categoryID uuid.UUID
		var amount int64
		if err := rows.Scan(&categoryID, &amount); err != nil {
			return nil, err
		}
		points = append(points, domain.CategoryPoint{
			CategoryID: categoryID.String(),
			Amount:     amount,
			Currency:   currency,
		})
	}
	return points, rows.Err()
}

func (s *Store) GetAccountHistory(ctx context.Context, userID, accountID uuid.UUID, from, to time.Time) ([]domain.BalancePoint, error) {
	query := `
		SELECT snapshot_date, balance
		FROM account_balance_snapshots
		WHERE user_id = $1 AND account_id = $2 AND snapshot_date >= $3 AND snapshot_date <= $4
		ORDER BY snapshot_date ASC
	`
	rows, err := s.pool.Query(ctx, query, userID, accountID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []domain.BalancePoint
	for rows.Next() {
		var date time.Time
		var balance int64
		if err := rows.Scan(&date, &balance); err != nil {
			return nil, err
		}
		points = append(points, domain.BalancePoint{
			Date:    date.Format("2006-01-02"),
			Balance: balance,
		})
	}
	return points, rows.Err()
}
