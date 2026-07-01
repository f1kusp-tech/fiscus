package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/budget-service/internal/repository"
	"github.com/fiscus/fiscus/services/budget-service/internal/service"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

type Handler struct {
	svc   *service.BudgetService
	store *repository.Store
	log   *slog.Logger
}

func NewHandler(svc *service.BudgetService, store *repository.Store, log *slog.Logger) *Handler {
	return &Handler{svc: svc, store: store, log: log}
}

func (h *Handler) Run(ctx context.Context, brokers []string, groupID string) error {
	errCh := make(chan error, 2)

	go func() {
		errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicLedger)
	}()
	go func() {
		errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicAuth)
	}()

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		return err
	}
}

func (h *Handler) consumeTopic(ctx context.Context, brokers []string, groupID, topic string) error {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		GroupID:  groupID,
		Topic:    topic,
		MinBytes: 1,
		MaxBytes: 10e6,
	})
	defer reader.Close()

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			h.log.Error("kafka fetch failed", "topic", topic, "error", err)
			continue
		}

		if err := h.handleMessage(ctx, msg.Value); err != nil {
			h.log.Error("message handle failed", "topic", topic, "error", err)
			continue
		}

		if err := reader.CommitMessages(ctx, msg); err != nil {
			h.log.Error("kafka commit failed", "topic", topic, "error", err)
		}
	}
}

func (h *Handler) handleMessage(ctx context.Context, raw []byte) error {
	var envelope events.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("unmarshal envelope: %w", err)
	}

	done, err := h.store.IsEventProcessed(ctx, envelope.EventID)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	correlationID := envelope.CorrelationID
	if correlationID == uuid.Nil {
		correlationID = envelope.EventID
	}

	var handleErr error
	switch envelope.EventType {
	case events.TypeTransactionCreated:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		tx := toServiceTransaction(payload)
		if err := h.svc.HandleTransactionCreated(ctx, tx, correlationID); err != nil {
			return err
		}
		handleErr = h.svc.HandleGoalTransactionCreated(ctx, tx, correlationID)

	case events.TypeTransactionUpdated:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		tx := toServiceTransaction(payload)
		if err := h.svc.HandleTransactionUpdated(ctx, tx, correlationID); err != nil {
			return err
		}
		handleErr = h.svc.HandleGoalTransactionUpdated(ctx, tx, correlationID)

	case events.TypeTransactionDeleted:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		tx := toServiceTransaction(payload)
		if err := h.svc.HandleTransactionDeleted(ctx, tx, correlationID); err != nil {
			return err
		}
		handleErr = h.svc.HandleGoalTransactionDeleted(ctx, tx, correlationID)

	case events.TypeTransferCompleted:
		var payload events.TransferPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleTransferCompleted(ctx, service.EventsTransfer{
			UserID:          payload.UserID,
			FromAccountID:   payload.FromAccountID,
			ToAccountID:     payload.ToAccountID,
			Amount:          payload.Amount,
			TransactionDate: payload.TransactionDate,
		}, correlationID)

	case events.TypeCategoryDeleted:
		var payload events.CategoryPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleCategoryDeleted(ctx, payload.UserID, payload.CategoryID)

	case events.TypeAccountDeleted:
		var payload events.AccountPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleAccountDeleted(ctx, payload.UserID, payload.AccountID)

	default:
		return nil
	}

	if handleErr != nil {
		return handleErr
	}

	return h.store.FinishEvent(ctx, envelope.EventID, envelope.EventType)
}

func toServiceTransaction(payload events.TransactionPayload) service.EventsTransaction {
	return service.EventsTransaction{
		UserID:             payload.UserID,
		AccountID:          payload.AccountID,
		CategoryID:         payload.CategoryID,
		Type:               payload.Type,
		Amount:             payload.Amount,
		TransactionDate:    payload.TransactionDate,
		PreviousAmount:     payload.PreviousAmount,
		PreviousCategoryID: payload.PreviousCategoryID,
		PreviousAccountID:  payload.PreviousAccountID,
		PreviousType:       payload.PreviousType,
	}
}
