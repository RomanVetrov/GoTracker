package queue

import (
	"testing"

	"gotracker/internal/order"
)

func TestDecodeOrderEvent(t *testing.T) {
	ord, err := DecodeOrderEvent(
		[]byte(`{"id":1,"name":"Petya","address":"Lenina","is_delivered":false}`),
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if ord.ID != 1 || ord.Customer != "Petya" {
		t.Fatalf("unexpected order: %+v", ord)
	}
}

func TestNewOrderCreatedEvent(t *testing.T) {
	event, err := NewOrderCreatedEvent(
		order.Order{ID: 9, Customer: "Petr", Address: "Lenina", IsDelivered: true},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if event.Topic != OrdersTopic || event.MessageKey != "9" {
		t.Fatalf("unexpected event meta: %+v", event)
	}
	if string(event.Payload) != `{"id":9,"name":"Petr","address":"Lenina","is_delivered":true}` {
		t.Fatalf("unexpected payload: %s", event.Payload)
	}
}

func TestDecodeOrderEventReturnsError(t *testing.T) {
	if _, err := DecodeOrderEvent([]byte("{broken")); err == nil {
		t.Fatal("expected decode error")
	}
}
