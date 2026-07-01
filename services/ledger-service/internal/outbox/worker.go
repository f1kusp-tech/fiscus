package outbox

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	pkgkafka "github.com/fiscus/fiscus/pkg/kafka"
	"github.com/fiscus/fiscus/services/ledger-service/internal/repository"
)

type Worker struct {
	store    *repository.Store
	producer *pkgkafka.Producer
	log      *slog.Logger
}

func NewWorker(store *repository.Store, producer *pkgkafka.Producer, log *slog.Logger) *Worker {
	return &Worker{store: store, producer: producer, log: log}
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
	messages, err := w.store.GetUnpublishedOutbox(ctx, 50)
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

		if err := w.store.MarkOutboxPublished(ctx, msg.ID); err != nil {
			w.log.Error("outbox mark published failed", "error", err, "id", msg.ID)
		}
	}
}
