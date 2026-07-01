package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/segmentio/kafka-go"
)

type Producer struct {
	brokers []string
	writers map[string]*kafka.Writer
}

func NewProducer(brokers []string) *Producer {
	return &Producer{
		brokers: brokers,
		writers: make(map[string]*kafka.Writer),
	}
}

func (p *Producer) getWriter(topic string) *kafka.Writer {
	if w, ok := p.writers[topic]; ok {
		return w
	}
	w := &kafka.Writer{
		Addr:     kafka.TCP(p.brokers...),
		Topic:    topic,
		Balancer: &kafka.Hash{},
	}
	p.writers[topic] = w
	return w
}

func (p *Producer) Publish(ctx context.Context, topic string, envelope events.Envelope) error {
	body, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(envelope.UserID.String()),
		Value: body,
	}

	if err := p.getWriter(topic).WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("write kafka message: %w", err)
	}

	return nil
}

func (p *Producer) Close() error {
	for _, w := range p.writers {
		if err := w.Close(); err != nil {
			return err
		}
	}
	return nil
}

func TopicForEvent(eventType string) string {
	switch eventType {
	case events.TypeUserRegistered, events.TypeUserDeleted:
		return events.TopicAuth
	case events.TypeUserProfileUpdated:
		return events.TopicUser
	case events.TypeAccountCreated, events.TypeAccountUpdated, events.TypeAccountDeleted,
		events.TypeCategoryCreated, events.TypeCategoryUpdated, events.TypeCategoryDeleted,
		events.TypeTransactionCreated, events.TypeTransactionUpdated, events.TypeTransactionDeleted,
		events.TypeTransferCompleted:
		return events.TopicLedger
	case events.TypeBudgetCreated, events.TypeBudgetUpdated,
		events.TypeBudgetThresholdReached, events.TypeBudgetExceeded,
		events.TypeGoalCreated, events.TypeGoalUpdated,
		events.TypeGoalMilestoneReached, events.TypeGoalCompleted:
		return events.TopicBudget
	default:
		return events.TopicAuth
	}
}
