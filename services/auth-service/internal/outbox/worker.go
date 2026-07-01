package outbox

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	pkgkafka "github.com/fiscus/fiscus/pkg/kafka"
	"github.com/fiscus/fiscus/services/auth-service/internal/domain"
)

type Worker struct {
	repo     domain.OutboxRepository
	producer *pkgkafka.Producer
	brokers  []string
	log      *slog.Logger
}

func NewWorker(repo domain.OutboxRepository, producer *pkgkafka.Producer, brokers []string, log *slog.Logger) *Worker {
	return &Worker{
		repo:     repo,
		producer: producer,
		brokers:  brokers,
		log:      log,
	}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.flush(ctx)
		}
	}
}

func (w *Worker) flush(ctx context.Context) {
	messages, err := w.repo.GetUnpublished(ctx, 50)
	if err != nil {
		w.log.Error("outbox fetch failed", "error", err)
		return
	}

	for _, msg := range messages {
		var envelope events.Envelope
		if err := json.Unmarshal(msg.Payload, &envelope); err != nil {
			w.log.Error("outbox unmarshal failed", "error", err, "event_id", msg.EventID)
			continue
		}

		topic := pkgkafka.TopicForEvent(msg.EventType)
		if err := w.producer.Publish(ctx, topic, envelope); err != nil {
			w.log.Error("outbox publish failed", "error", err, "event_id", msg.EventID)
			continue
		}

		if err := w.repo.MarkPublished(ctx, msg.ID); err != nil {
			w.log.Error("outbox mark published failed", "error", err, "id", msg.ID)
		}
	}
}
