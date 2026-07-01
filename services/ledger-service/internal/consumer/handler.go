package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/ledger-service/internal/repository"
	"github.com/fiscus/fiscus/services/ledger-service/internal/service"
	"github.com/segmentio/kafka-go"
)

type Handler struct {
	svc   *service.LedgerService
	store *repository.Store
	log   *slog.Logger
}

func NewHandler(svc *service.LedgerService, store *repository.Store, log *slog.Logger) *Handler {
	return &Handler{svc: svc, store: store, log: log}
}

func (h *Handler) Run(ctx context.Context, brokers []string, groupID string) error {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		GroupID:  groupID,
		Topic:    events.TopicAuth,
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
			h.log.Error("kafka fetch failed", "error", err)
			continue
		}

		if err := h.handleMessage(ctx, msg.Value); err != nil {
			h.log.Error("message handle failed", "error", err)
			continue
		}

		if err := reader.CommitMessages(ctx, msg); err != nil {
			h.log.Error("kafka commit failed", "error", err)
		}
	}
}

func (h *Handler) handleMessage(ctx context.Context, raw []byte) error {
	var envelope events.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("unmarshal envelope: %w", err)
	}

	if envelope.EventType != events.TypeUserRegistered {
		return nil
	}

	done, err := h.store.IsEventProcessed(ctx, envelope.EventID)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	var payload events.UserRegisteredPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal payload: %w", err)
	}

	if err := h.svc.SeedDefaultCategories(ctx, payload.UserID); err != nil {
		return err
	}

	if err := h.store.FinishEvent(ctx, envelope.EventID, envelope.EventType); err != nil {
		return err
	}

	h.log.Info("default categories seeded", "user_id", payload.UserID.String())
	return nil
}
