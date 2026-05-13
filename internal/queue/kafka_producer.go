package queue

import (
	"context"
	"time"

	"github.com/segmentio/kafka-go"
)

type messageWriter interface {
	WriteMessages(context.Context, ...kafka.Message) error
	Close() error
}

// Producer отправляет outbox-события в Kafka.
type Producer struct {
	writer messageWriter
	now    func() time.Time
}

// NewProducer создает Kafka producer для указанного брокера.
func NewProducer(broker string) *Producer {
	return &Producer{
		writer: &kafka.Writer{
			Addr:                   kafka.TCP(broker),
			Balancer:               &kafka.Hash{},
			RequiredAcks:           kafka.RequireAll,
			AllowAutoTopicCreation: false,
		},
		now: time.Now,
	}
}

// Publish отправляет одно outbox-событие в Kafka.
func (p *Producer) Publish(ctx context.Context, event OutboxEvent) error {
	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic: event.Topic,
		Key:   []byte(event.MessageKey),
		Value: event.Payload,
		Time:  p.now(),
	})
}

// Close закрывает Kafka writer.
func (p *Producer) Close() error {
	return p.writer.Close()
}
