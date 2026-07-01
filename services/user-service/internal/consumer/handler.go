package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/user-service/internal/domain"
	"github.com/fiscus/fiscus/services/user-service/internal/service"
	"github.com/segmentio/kafka-go"
)

type Handler struct {
	profiles *service.ProfileService
	events   domain.EventRepository
	log      *slog.Logger
}

func NewHandler(profiles *service.ProfileService, events domain.EventRepository, log *slog.Logger) *Handler {
	return &Handler{
		profiles: profiles,
		events:   events,
		log:      log,
	}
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

	done, err := h.events.IsProcessed(ctx, envelope.EventID)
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

	if err := h.profiles.CreateDefaultProfile(ctx, payload.UserID, payload.Email); err != nil {
		return err
	}

	if err := h.events.Finish(ctx, envelope.EventID, envelope.EventType); err != nil {
		return err
	}

	h.log.Info("profile created", "user_id", payload.UserID.String())
	return nil
}
