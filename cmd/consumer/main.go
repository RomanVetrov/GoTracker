package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"gotracker/internal/queue"

	"github.com/joho/godotenv"
	"github.com/segmentio/kafka-go"
)

var loadDotEnv = godotenv.Load
var runKafkaConsumer = queue.RunConsumer

// main запускает отдельный Kafka consumer для событий заказов.
func main() {
	slog.SetDefault(
		slog.New(
			slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
		),
	)

	loadEnv()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		slog.Error("Kafka consumer завершился с ошибкой", "error", err)
		os.Exit(1)
	}
}

// run запускает Kafka consumer с конфигурацией из окружения.
func run(ctx context.Context) error {
	loadEnv()

	broker := brokerFromEnv()
	return runKafkaConsumer(ctx, queue.ConsumerConfig{
		ServiceName: "GoTrackerConsumer",
		Brokers:     []string{broker},
		Topic:       queue.OrdersTopic,
		GroupID:     queue.ConsumerGroup,
	}, func(_ context.Context, msg kafka.Message) error {
		return processOrderMessage(msg)
	})
}

// loadEnv загружает переменные окружения для consumer-процесса.
func loadEnv() {
	if err := loadDotEnv(); err != nil {
		slog.Warn("Файл .env не найден")
	}
}

// brokerFromEnv возвращает Kafka broker из окружения или значение по умолчанию.
func brokerFromEnv() string {
	broker := os.Getenv("KAFKA_BROKER")
	if broker == "" {
		return queue.DefaultKafkaBroker
	}
	return broker
}

// processOrderMessage декодирует Kafka-сообщение и пишет его в лог.
func processOrderMessage(msg kafka.Message) error {
	ord, err := queue.DecodeOrderEvent(msg.Value)
	if err != nil {
		return err
	}

	slog.Info(
		"Получено событие нового заказа",
		"id",
		ord.ID,
		"customer",
		ord.Customer,
		"address",
		ord.Address,
		"is_delivered",
		ord.IsDelivered,
	)
	return nil
}
