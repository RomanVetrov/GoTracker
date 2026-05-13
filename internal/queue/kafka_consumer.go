package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/segmentio/kafka-go"
)

type messageReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

var newKafkaReader = func(cfg kafka.ReaderConfig) messageReader {
	return kafka.NewReader(cfg)
}

// ConsumerConfig хранит настройки Kafka consumer.
type ConsumerConfig struct {
	ServiceName string
	Brokers     []string
	Topic       string
	GroupID     string
}

// MessageHandler обрабатывает одно Kafka-сообщение.
type MessageHandler func(context.Context, kafka.Message) error

// RunConsumer читает сообщения из Kafka и коммитит offset после обработки.
func RunConsumer(ctx context.Context, cfg ConsumerConfig, handler MessageHandler) error {
	reader := newKafkaReader(kafka.ReaderConfig{
		Brokers:     cfg.Brokers,
		Topic:       cfg.Topic,
		GroupID:     cfg.GroupID,
		StartOffset: kafka.FirstOffset,
		MinBytes:    1,
		MaxBytes:    10e6,
	})
	defer func() {
		if err := reader.Close(); err != nil {
			slog.Error(
				"Не удалось закрыть Kafka reader",
				"service",
				cfg.ServiceName,
				"error",
				err,
			)
		}
	}()

	slog.Info(
		"Kafka consumer слушает topic",
		"service",
		cfg.ServiceName,
		"topic",
		cfg.Topic,
		"group",
		cfg.GroupID,
		"brokers",
		cfg.Brokers,
	)

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				slog.Info("Kafka consumer остановлен", "service", cfg.ServiceName)
				return nil
			}
			return fmt.Errorf("%s: fetch message: %w", cfg.ServiceName, err)
		}

		if err := handler(ctx, msg); err != nil {
			slog.Error(
				"Ошибка обработки Kafka-сообщения",
				"service",
				cfg.ServiceName,
				"partition",
				msg.Partition,
				"offset",
				msg.Offset,
				"error",
				err,
			)
			continue
		}

		if err := reader.CommitMessages(ctx, msg); err != nil {
			if errors.Is(err, context.Canceled) {
				slog.Info(
					"Kafka consumer остановлен до commit",
					"service",
					cfg.ServiceName,
				)
				return nil
			}
			slog.Error(
				"Ошибка commit Kafka-сообщения",
				"service",
				cfg.ServiceName,
				"partition",
				msg.Partition,
				"offset",
				msg.Offset,
				"error",
				err,
			)
		}
	}
}
