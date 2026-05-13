package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

type writerStub struct {
	messages []kafka.Message
	writeErr error
	closeErr error
}

func (s *writerStub) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.messages = append(s.messages, msgs...)
	return nil
}

func (s *writerStub) Close() error {
	return s.closeErr
}

func TestNewProducer(t *testing.T) {
	producer := NewProducer("localhost:9092")
	if producer == nil || producer.writer == nil || producer.now == nil {
		t.Fatal("expected producer with initialized dependencies")
	}
}

func TestProducerPublish(t *testing.T) {
	writer := &writerStub{}
	fixedTime := time.Unix(123, 0)
	producer := &Producer{
		writer: writer,
		now:    func() time.Time { return fixedTime },
	}

	err := producer.Publish(context.Background(), OutboxEvent{
		Topic:      OrdersTopic,
		MessageKey: "7",
		Payload:    []byte(`{"id":7}`),
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(writer.messages) != 1 {
		t.Fatalf("expected one message, got %d", len(writer.messages))
	}

	msg := writer.messages[0]
	if msg.Topic != OrdersTopic || string(msg.Key) != "7" || string(msg.Value) != `{"id":7}` {
		t.Fatalf("unexpected message: %+v", msg)
	}
	if !msg.Time.Equal(fixedTime) {
		t.Fatalf("expected fixed time %v, got %v", fixedTime, msg.Time)
	}
}

func TestProducerPublishReturnsWriterError(t *testing.T) {
	producer := &Producer{
		writer: &writerStub{writeErr: errors.New("write failed")},
		now:    time.Now,
	}

	if err := producer.Publish(context.Background(), OutboxEvent{}); err == nil {
		t.Fatal("expected writer error")
	}
}

func TestProducerClose(t *testing.T) {
	producer := &Producer{writer: &writerStub{}}
	if err := producer.Close(); err != nil {
		t.Fatalf("expected no close error, got %v", err)
	}
}
