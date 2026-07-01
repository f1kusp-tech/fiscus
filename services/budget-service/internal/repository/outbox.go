package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/pkg/processed"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func insertOutbox(ctx context.Context, tx pgx.Tx, envelope events.Envelope) error {
	raw, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}

	query := `
		INSERT INTO outbox (id, event_id, event_type, payload)
		VALUES ($1, $2, $3, $4)
	`
	_, err = tx.Exec(ctx, query, uuid.New(), envelope.EventID, envelope.EventType, raw)
	if err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}
	return nil
}

func (s *Store) GetUnpublishedOutbox(ctx context.Context, limit int) ([]OutboxMessage, error) {
	query := `
		SELECT id, event_id, event_type, payload
		FROM outbox
		WHERE published_at IS NULL
		ORDER BY created_at ASC
		LIMIT $1
	`
	rows, err := s.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("query outbox: %w", err)
	}
	defer rows.Close()

	var messages []OutboxMessage
	for rows.Next() {
		var msg OutboxMessage
		if err := rows.Scan(&msg.ID, &msg.EventID, &msg.EventType, &msg.Payload); err != nil {
			return nil, fmt.Errorf("scan outbox: %w", err)
		}
		messages = append(messages, msg)
	}
	return messages, rows.Err()
}

func (s *Store) MarkOutboxPublished(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE outbox SET published_at = $1 WHERE id = $2`
	_, err := s.pool.Exec(ctx, query, time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("mark outbox published: %w", err)
	}
	return nil
}

func (s *Store) IsEventProcessed(ctx context.Context, eventID uuid.UUID) (bool, error) {
	return processed.IsProcessed(ctx, s.pool, eventID)
}

func (s *Store) FinishEvent(ctx context.Context, eventID uuid.UUID, eventType string) error {
	return processed.Mark(ctx, s.pool, eventID, eventType)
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

type OutboxMessage struct {
	ID        uuid.UUID
	EventID   uuid.UUID
	EventType string
	Payload   []byte
}
