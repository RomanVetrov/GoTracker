package queue

import (
	"context"
	"errors"
	"testing"
	"time"
)

type outboxRepoStub struct {
	events      []OutboxEvent
	lastLimit   int
	publishedID []int64
	failedID    []int64
	returnErr   error
}

func (s *outboxRepoStub) ProcessPendingOutbox(
	ctx context.Context,
	limit int,
	handler func(context.Context, OutboxEvent) error,
) error {
	s.lastLimit = limit
	if s.returnErr != nil {
		return s.returnErr
	}

	for _, event := range s.events {
		if err := handler(ctx, event); err != nil {
			s.failedID = append(s.failedID, event.ID)
			continue
		}
		s.publishedID = append(s.publishedID, event.ID)
	}

	return nil
}

type relayPublisherStub struct {
	published []OutboxEvent
	failForID int64
}

func (s *relayPublisherStub) Publish(_ context.Context, event OutboxEvent) error {
	if event.ID == s.failForID {
		return errors.New("publish failed")
	}
	s.published = append(s.published, event)
	return nil
}

func TestRelayProcessOncePublishesPendingEvents(t *testing.T) {
	repo := &outboxRepoStub{
		events: []OutboxEvent{
			{ID: 1, Topic: OrdersTopic, MessageKey: "1", Payload: []byte(`{"id":1}`)},
			{ID: 2, Topic: OrdersTopic, MessageKey: "2", Payload: []byte(`{"id":2}`)},
		},
	}
	publisher := &relayPublisherStub{}
	relay := NewRelay(repo, publisher, time.Second, 10)

	if err := relay.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if repo.lastLimit != 10 {
		t.Fatalf("expected limit 10, got %d", repo.lastLimit)
	}
	if len(publisher.published) != 2 {
		t.Fatalf("expected 2 published events, got %d", len(publisher.published))
	}
}

func TestRelayProcessOnceLeavesFailedEventPending(t *testing.T) {
	repo := &outboxRepoStub{
		events: []OutboxEvent{
			{ID: 7, Topic: OrdersTopic, MessageKey: "7", Payload: []byte(`{"id":7}`)},
			{ID: 8, Topic: OrdersTopic, MessageKey: "8", Payload: []byte(`{"id":8}`)},
		},
	}
	publisher := &relayPublisherStub{failForID: 8}
	relay := NewRelay(repo, publisher, time.Second, 50)

	if err := relay.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(repo.publishedID) != 1 || repo.publishedID[0] != 7 {
		t.Fatalf("expected only event 7 published, got %v", repo.publishedID)
	}
	if len(repo.failedID) != 1 || repo.failedID[0] != 8 {
		t.Fatalf("expected event 8 failed, got %v", repo.failedID)
	}
}

func TestRelayProcessOnceReturnsRepositoryError(t *testing.T) {
	repo := &outboxRepoStub{returnErr: errors.New("db down")}
	publisher := &relayPublisherStub{}
	relay := NewRelay(repo, publisher, time.Second, 50)

	err := relay.ProcessOnce(context.Background())
	if err == nil || err.Error() != "db down" {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestNewRelayUsesDefaults(t *testing.T) {
	relay := NewRelay(&outboxRepoStub{}, &relayPublisherStub{}, 0, 0)

	if relay.pollInterval != OutboxPollInterval {
		t.Fatalf("expected default poll interval, got %v", relay.pollInterval)
	}
	if relay.batchSize != OutboxBatchSize {
		t.Fatalf("expected default batch size, got %d", relay.batchSize)
	}
}

func TestRelayRunStopsOnCanceledContext(t *testing.T) {
	repo := &outboxRepoStub{
		events: []OutboxEvent{
			{ID: 1, Topic: OrdersTopic, MessageKey: "1", Payload: []byte(`{"id":1}`)},
		},
	}
	publisher := &relayPublisherStub{}
	relay := NewRelay(repo, publisher, time.Millisecond, 1)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		relay.Run(ctx)
		close(done)
	}()

	time.Sleep(5 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected relay to stop after context cancellation")
	}
	if len(publisher.published) == 0 {
		t.Fatal("expected relay to publish at least one event")
	}
}
