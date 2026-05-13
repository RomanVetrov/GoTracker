package queue

import (
	"context"
	"errors"
	"testing"

	"github.com/segmentio/kafka-go"
)

type fetchResult struct {
	msg kafka.Message
	err error
}

type readerStub struct {
	fetchResults []fetchResult
	commitErrs   []error
	commitCalls  []kafka.Message
	closeCalls   int
}

func (s *readerStub) FetchMessage(context.Context) (kafka.Message, error) {
	if len(s.fetchResults) == 0 {
		return kafka.Message{}, context.Canceled
	}

	result := s.fetchResults[0]
	s.fetchResults = s.fetchResults[1:]
	return result.msg, result.err
}

func (s *readerStub) CommitMessages(_ context.Context, msgs ...kafka.Message) error {
	s.commitCalls = append(s.commitCalls, msgs...)
	if len(s.commitErrs) == 0 {
		return nil
	}

	err := s.commitErrs[0]
	s.commitErrs = s.commitErrs[1:]
	return err
}

func (s *readerStub) Close() error {
	s.closeCalls++
	return nil
}

func withReaderStub(t *testing.T, stub *readerStub, capture *kafka.ReaderConfig) {
	t.Helper()

	oldFactory := newKafkaReader
	newKafkaReader = func(cfg kafka.ReaderConfig) messageReader {
		if capture != nil {
			*capture = cfg
		}
		return stub
	}
	t.Cleanup(func() {
		newKafkaReader = oldFactory
	})
}

func TestRunConsumerProcessesAndCommitsMessages(t *testing.T) {
	stub := &readerStub{
		fetchResults: []fetchResult{
			{msg: kafka.Message{Partition: 1, Offset: 10, Value: []byte("ok")}},
			{err: context.Canceled},
		},
	}

	var cfg kafka.ReaderConfig
	withReaderStub(t, stub, &cfg)

	handled := 0
	err := RunConsumer(context.Background(), ConsumerConfig{
		ServiceName: "svc",
		Brokers:     []string{"localhost:9092"},
		Topic:       OrdersTopic,
		GroupID:     ConsumerGroup,
	}, func(_ context.Context, msg kafka.Message) error {
		handled++
		if string(msg.Value) != "ok" {
			t.Fatalf("unexpected message value: %s", msg.Value)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if handled != 1 {
		t.Fatalf("expected one handled message, got %d", handled)
	}
	if len(stub.commitCalls) != 1 {
		t.Fatalf("expected one commit, got %d", len(stub.commitCalls))
	}
	if stub.closeCalls != 1 {
		t.Fatalf("expected one close call, got %d", stub.closeCalls)
	}
	if cfg.Topic != OrdersTopic || cfg.GroupID != ConsumerGroup {
		t.Fatalf("unexpected reader config: %+v", cfg)
	}
}

func TestRunConsumerContinuesOnHandlerError(t *testing.T) {
	stub := &readerStub{
		fetchResults: []fetchResult{
			{msg: kafka.Message{Value: []byte("bad")}},
			{err: context.Canceled},
		},
	}
	withReaderStub(t, stub, nil)

	err := RunConsumer(context.Background(), ConsumerConfig{}, func(context.Context, kafka.Message) error {
		return errors.New("handler failed")
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(stub.commitCalls) != 0 {
		t.Fatalf("expected no commit calls, got %d", len(stub.commitCalls))
	}
}

func TestRunConsumerReturnsFetchError(t *testing.T) {
	stub := &readerStub{
		fetchResults: []fetchResult{{err: errors.New("fetch failed")}},
	}
	withReaderStub(t, stub, nil)

	err := RunConsumer(context.Background(), ConsumerConfig{ServiceName: "svc"}, func(context.Context, kafka.Message) error {
		return nil
	})
	if err == nil || err.Error() != "svc: fetch message: fetch failed" {
		t.Fatalf("expected wrapped fetch error, got %v", err)
	}
}

func TestRunConsumerStopsOnCommitCanceled(t *testing.T) {
	stub := &readerStub{
		fetchResults: []fetchResult{{msg: kafka.Message{Value: []byte("ok")}}},
		commitErrs:   []error{context.Canceled},
	}
	withReaderStub(t, stub, nil)

	err := RunConsumer(context.Background(), ConsumerConfig{ServiceName: "svc"}, func(context.Context, kafka.Message) error {
		return nil
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestRunConsumerContinuesOnCommitError(t *testing.T) {
	stub := &readerStub{
		fetchResults: []fetchResult{
			{msg: kafka.Message{Value: []byte("ok")}},
			{err: context.Canceled},
		},
		commitErrs: []error{errors.New("commit failed")},
	}
	withReaderStub(t, stub, nil)

	err := RunConsumer(context.Background(), ConsumerConfig{ServiceName: "svc"}, func(context.Context, kafka.Message) error {
		return nil
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(stub.commitCalls) != 1 {
		t.Fatalf("expected one commit attempt, got %d", len(stub.commitCalls))
	}
}
