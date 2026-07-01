package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/defaults"
	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/analytics-service/internal/config"
	"github.com/fiscus/fiscus/services/analytics-service/internal/domain"
	"github.com/fiscus/fiscus/services/analytics-service/internal/repository"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

type AnalyticsService struct {
	store *repository.Store
	redis *goredis.Client
	cfg   config.Config
}

func NewAnalyticsService(store *repository.Store, redis *goredis.Client, cfg config.Config) *AnalyticsService {
	return &AnalyticsService{store: store, redis: redis, cfg: cfg}
}

func (s *AnalyticsService) GetDashboard(ctx context.Context, userID uuid.UUID, currency string) (*domain.Dashboard, error) {
	if currency == "" {
		currency = defaults.Currency
	}

	cacheKey := fmt.Sprintf("analytics:dashboard:%s:%s", userID.String(), currency)
	if s.redis != nil {
		cached, err := s.redis.Get(ctx, cacheKey).Bytes()
		if err == nil {
			var dash domain.Dashboard
			if json.Unmarshal(cached, &dash) == nil {
				return &dash, nil
			}
		}
	}

	dash, err := s.store.GetDashboard(ctx, userID, currency)
	if err != nil {
		return nil, err
	}

	if s.redis != nil {
		if raw, err := json.Marshal(dash); err == nil {
			_ = s.redis.Set(ctx, cacheKey, raw, s.cfg.CacheTTL).Err()
		}
	}
	return dash, nil
}

func (s *AnalyticsService) GetCashflow(ctx context.Context, userID uuid.UUID, from, to time.Time, currency, granularity string) ([]domain.CashflowPoint, error) {
	if currency == "" {
		currency = defaults.Currency
	}
	if granularity == "" {
		granularity = "day"
	}
	return s.store.GetCashflow(ctx, userID, from, to, currency, granularity)
}

func (s *AnalyticsService) GetCategories(ctx context.Context, userID uuid.UUID, from, to time.Time, currency string) ([]domain.CategoryPoint, error) {
	if currency == "" {
		currency = defaults.Currency
	}
	return s.store.GetCategorySpending(ctx, userID, from, to, currency)
}

func (s *AnalyticsService) GetAccountHistory(ctx context.Context, userID, accountID uuid.UUID, from, to time.Time) ([]domain.BalancePoint, error) {
	return s.store.GetAccountHistory(ctx, userID, accountID, from, to)
}

func (s *AnalyticsService) HandleAccountCreated(ctx context.Context, payload events.AccountPayload) error {
	return s.store.HandleAccountCreated(ctx, payload)
}

func (s *AnalyticsService) HandleTransaction(ctx context.Context, payload events.TransactionPayload, reverse bool) error {
	if payload.Type == "transfer" {
		return nil
	}
	date, err := time.Parse("2006-01-02", payload.TransactionDate)
	if err != nil {
		return err
	}

	var categoryID *string
	if payload.CategoryID != nil {
		v := payload.CategoryID.String()
		categoryID = &v
	}

	delta := domain.TransactionDelta{
		UserID:          payload.UserID.String(),
		AccountID:       payload.AccountID.String(),
		CategoryID:      categoryID,
		Type:            payload.Type,
		Amount:          payload.Amount,
		Currency:        payload.Currency,
		TransactionDate: date,
	}
	return s.store.ApplyTransactionDelta(ctx, delta, reverse)
}

func (s *AnalyticsService) HandleTransactionUpdated(ctx context.Context, payload events.TransactionPayload) error {
	if payload.PreviousAmount != nil && payload.PreviousCategoryID != nil {
		prev := payload
		prev.CategoryID = payload.PreviousCategoryID
		prev.Amount = *payload.PreviousAmount
		if err := s.HandleTransaction(ctx, prev, true); err != nil {
			return err
		}
	}
	return s.HandleTransaction(ctx, payload, false)
}

func (s *AnalyticsService) HandleTransferCompleted(ctx context.Context, payload events.TransferPayload) error {
	return s.store.HandleTransferCompleted(ctx, payload)
}

func (s *AnalyticsService) InvalidateDashboardCache(ctx context.Context, userID uuid.UUID) {
	if s.redis == nil {
		return
	}
	pattern := fmt.Sprintf("analytics:dashboard:%s:*", userID.String())
	iter := s.redis.Scan(ctx, 0, pattern, 10).Iterator()
	for iter.Next(ctx) {
		_ = s.redis.Del(ctx, iter.Val()).Err()
	}
}
