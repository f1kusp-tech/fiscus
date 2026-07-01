package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/analytics-service/internal/repository"
	"github.com/fiscus/fiscus/services/analytics-service/internal/service"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

type Handler struct {
	svc   *service.AnalyticsService
	store *repository.Store
	log   *slog.Logger
}

func NewHandler(svc *service.AnalyticsService, store *repository.Store, log *slog.Logger) *Handler {
	return &Handler{svc: svc, store: store, log: log}
}

func (h *Handler) Run(ctx context.Context, brokers []string, groupID string) error {
	errCh := make(chan error, 2)
	go func() { errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicLedger) }()
	go func() { errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicAuth) }()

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

	if envelope.EventType == events.TypeUserRegistered {
		return nil
	}

	done, err := h.store.IsEventProcessed(ctx, envelope.EventID)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	var handleErr error
	switch envelope.EventType {
	case events.TypeAccountCreated:
		var payload events.AccountPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleAccountCreated(ctx, payload)

	case events.TypeTransactionCreated:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleTransaction(ctx, payload, false)

	case events.TypeTransactionUpdated:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleTransactionUpdated(ctx, payload)

	case events.TypeTransactionDeleted:
		var payload events.TransactionPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleTransaction(ctx, payload, true)

	case events.TypeTransferCompleted:
		var payload events.TransferPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleTransferCompleted(ctx, payload)

	default:
		return nil
	}

	if handleErr != nil {
		return handleErr
	}

	if envelope.UserID != uuid.Nil {
		h.svc.InvalidateDashboardCache(ctx, envelope.UserID)
	}

	return h.store.FinishEvent(ctx, envelope.EventID, envelope.EventType)
}
