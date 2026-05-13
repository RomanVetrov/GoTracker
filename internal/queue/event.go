package queue

import (
	"encoding/json"
	"strconv"
	"time"

	"gotracker/internal/order"
)

// OutboxEvent описывает событие, сохраненное в таблице outbox.
type OutboxEvent struct {
	ID          int64      `db:"id"`
	Topic       string     `db:"topic"`
	MessageKey  string     `db:"message_key"`
	Payload     []byte     `db:"payload"`
	CreatedAt   time.Time  `db:"created_at"`
	PublishedAt *time.Time `db:"published_at"`
	Attempts    int        `db:"attempts"`
	LastError   *string    `db:"last_error"`
}

// NewOrderCreatedEvent собирает outbox-событие для созданного заказа.
func NewOrderCreatedEvent(ord order.Order) (OutboxEvent, error) {
	payload, err := json.Marshal(ord)
	if err != nil {
		return OutboxEvent{}, err
	}

	return OutboxEvent{
		Topic:      OrdersTopic,
		MessageKey: strconv.FormatInt(ord.ID, 10),
		Payload:    payload,
	}, nil
}

// DecodeOrderEvent превращает Kafka payload обратно в заказ.
func DecodeOrderEvent(data []byte) (order.Order, error) {
	var ord order.Order
	if err := json.Unmarshal(data, &ord); err != nil {
		return order.Order{}, err
	}
	return ord, nil
}
