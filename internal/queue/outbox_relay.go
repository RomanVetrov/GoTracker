package queue

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// OutboxRepository описывает операции relay над хранилищем outbox.
type OutboxRepository interface {
	ProcessPendingOutbox(
		ctx context.Context,
		limit int,
		handler func(context.Context, OutboxEvent) error,
	) error
}

// RelayPublisher публикует outbox-события в брокер.
type RelayPublisher interface {
	Publish(ctx context.Context, event OutboxEvent) error
}

// Relay вычитывает неотправленные события и шлет их в Kafka.
type Relay struct {
	repo         OutboxRepository
	publisher    RelayPublisher
	pollInterval time.Duration
	batchSize    int
}

// NewRelay создает фоновый обработчик outbox-событий.
func NewRelay(
	repo OutboxRepository,
	publisher RelayPublisher,
	pollInterval time.Duration,
	batchSize int,
) *Relay {
	if pollInterval <= 0 {
		pollInterval = OutboxPollInterval
	}
	if batchSize <= 0 {
		batchSize = OutboxBatchSize
	}

	return &Relay{
		repo:         repo,
		publisher:    publisher,
		pollInterval: pollInterval,
		batchSize:    batchSize,
	}
}

// Run циклически запускает отправку событий из outbox.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()

	for {
		if err := r.ProcessOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("Итерация outbox relay завершилась ошибкой", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ProcessOnce делает один проход по pending-событиям outbox.
func (r *Relay) ProcessOnce(ctx context.Context) error {
	return r.repo.ProcessPendingOutbox(
		ctx,
		r.batchSize,
		func(ctx context.Context, event OutboxEvent) error {
			return r.publisher.Publish(ctx, event)
		},
	)
}
