package repository

import (
	"context"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/analytics-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (s *Store) HandleTransferCompleted(ctx context.Context, payload events.TransferPayload) error {
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return err
	}

	fromDelta := domain.TransactionDelta{
		UserID:          payload.UserID.String(),
		AccountID:       payload.FromAccountID.String(),
		Type:            "transfer",
		Amount:          payload.Amount,
		Currency:        payload.Currency,
		TransactionDate: date,
	}
	toDelta := domain.TransactionDelta{
		UserID:          payload.UserID.String(),
		AccountID:       payload.ToAccountID.String(),
		Type:            "transfer",
		Amount:          payload.Amount,
		Currency:        payload.Currency,
		TransactionDate: date,
	}

	return s.RunInTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := s.applyTransferLeg(ctx, tx, fromDelta, true); err != nil {
			return err
		}
		return s.applyTransferLeg(ctx, tx, toDelta, false)
	})
}

func (s *Store) applyTransferLeg(ctx context.Context, tx pgx.Tx, delta domain.TransactionDelta, isOut bool) error {
	accountType, err := s.getAccountType(ctx, tx, delta.AccountID)
	if err != nil {
		return err
	}
	balDelta := domain.BalanceDelta(accountType, "transfer", delta.Amount, isOut)
	if balDelta == 0 {
		return nil
	}
	return s.updateAccountBalance(ctx, tx, delta, balDelta)
}
