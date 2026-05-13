package main

import (
	"context"
	"errors"
	"testing"

	"gotracker/internal/queue"

	"github.com/segmentio/kafka-go"
)

func TestBrokerFromEnv(t *testing.T) {
	t.Setenv("KAFKA_BROKER", "")
	if got := brokerFromEnv(); got != "localhost:9092" {
		t.Fatalf("expected default broker, got %q", got)
	}

	t.Setenv("KAFKA_BROKER", "kafka:29092")
	if got := brokerFromEnv(); got != "kafka:29092" {
		t.Fatalf("expected custom broker, got %q", got)
	}
}

func TestProcessOrderMessage(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{"id":3,"name":"Petya","address":"Lenina","is_delivered":true}`),
	}

	if err := processOrderMessage(msg); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestProcessOrderMessageReturnsDecodeError(t *testing.T) {
	msg := kafka.Message{Value: []byte(`{broken`)}
	if err := processOrderMessage(msg); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestLoadEnvCallsLoader(t *testing.T) {
	oldLoad := loadDotEnv
	t.Cleanup(func() {
		loadDotEnv = oldLoad
	})

	called := 0
	loadDotEnv = func(...string) error {
		called++
		return nil
	}
	loadEnv()

	loadDotEnv = func(...string) error {
		called++
		return errors.New("missing")
	}
	loadEnv()

	if called != 2 {
		t.Fatalf("expected loader to be called twice, got %d", called)
	}
}

func TestRunUsesConfiguredBroker(t *testing.T) {
	oldLoad := loadDotEnv
	oldRun := runKafkaConsumer
	t.Cleanup(func() {
		loadDotEnv = oldLoad
		runKafkaConsumer = oldRun
	})

	loadCalls := 0
	loadDotEnv = func(...string) error {
		loadCalls++
		return nil
	}

	t.Setenv("KAFKA_BROKER", "kafka:29092")

	called := false
	runKafkaConsumer = func(
		_ context.Context,
		cfg queue.ConsumerConfig,
		handler queue.MessageHandler,
	) error {
		called = true
		if len(cfg.Brokers) != 1 || cfg.Brokers[0] != "kafka:29092" {
			t.Fatalf("unexpected broker config: %+v", cfg)
		}
		return handler(context.Background(), kafka.Message{
			Value: []byte(`{"id":1,"name":"Petya","address":"Lenina","is_delivered":false}`),
		})
	}

	if err := run(context.Background()); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !called {
		t.Fatal("expected runKafkaConsumer to be called")
	}
	if loadCalls != 1 {
		t.Fatalf("expected loadEnv once, got %d", loadCalls)
	}
}

func TestRunReturnsConsumerError(t *testing.T) {
	oldLoad := loadDotEnv
	oldRun := runKafkaConsumer
	t.Cleanup(func() {
		loadDotEnv = oldLoad
		runKafkaConsumer = oldRun
	})

	loadDotEnv = func(...string) error { return nil }
	runKafkaConsumer = func(context.Context, queue.ConsumerConfig, queue.MessageHandler) error {
		return errors.New("consumer failed")
	}

	if err := run(context.Background()); err == nil || err.Error() != "consumer failed" {
		t.Fatalf("expected consumer failed error, got %v", err)
	}
}
