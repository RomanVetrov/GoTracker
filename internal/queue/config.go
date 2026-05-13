package queue

import "time"

// Константы очереди и фоновой обработки outbox.
const (
	OrdersTopic        = "orders"
	ConsumerGroup      = "gotracker-orders-consumer"
	OutboxBatchSize    = 50
	DefaultKafkaBroker = "localhost:9092"
)

// OutboxPollInterval задает паузу между проходами relay.
const OutboxPollInterval = time.Second
