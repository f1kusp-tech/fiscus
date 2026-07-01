package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/notification-service/internal/repository"
	"github.com/fiscus/fiscus/services/notification-service/internal/service"
	"github.com/segmentio/kafka-go"
)

type Handler struct {
	svc   *service.NotificationService
	store *repository.Store
	log   *slog.Logger
}

func NewHandler(svc *service.NotificationService, store *repository.Store, log *slog.Logger) *Handler {
	return &Handler{svc: svc, store: store, log: log}
}

func (h *Handler) Run(ctx context.Context, brokers []string, groupID string) error {
	errCh := make(chan error, 2)
	go func() { errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicAuth) }()
	go func() { errCh <- h.consumeTopic(ctx, brokers, groupID, events.TopicBudget) }()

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

	var handleErr error
	switch envelope.EventType {
	case events.TypeUserRegistered:
		var payload events.UserRegisteredPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleUserRegistered(ctx, payload)

	case events.TypeBudgetThresholdReached:
		var payload events.BudgetAlertPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleBudgetAlert(ctx, payload, false)

	case events.TypeBudgetExceeded:
		var payload events.BudgetAlertPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleBudgetAlert(ctx, payload, true)

	case events.TypeGoalMilestoneReached:
		var payload events.GoalAlertPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleGoalAlert(ctx, payload, false)

	case events.TypeGoalCompleted:
		var payload events.GoalAlertPayload
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		handleErr = h.svc.HandleGoalAlert(ctx, payload, true)

	default:
		return nil
	}

	if handleErr != nil {
		return handleErr
	}

	return h.store.FinishEvent(ctx, envelope.EventID, envelope.EventType)
}
