package repository

import (
	"context"
	"errors"
	"testing"

	"gotracker/internal/order"
)

func TestInMemoryOrderRepoAddAndGetByID(t *testing.T) {
	repo := NewInMemoryOrderRepo()

	first, err := repo.Add(context.Background(), order.Order{Customer: "Petr"})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	second, err := repo.Add(context.Background(), order.Order{Customer: "Ann"})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if first.ID != 1 || second.ID != 2 {
		t.Fatalf("expected sequential ids 1 and 2, got %d and %d", first.ID, second.ID)
	}

	got, err := repo.GetByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Customer != "Ann" {
		t.Fatalf("expected Ann, got %s", got.Customer)
	}
}

func TestInMemoryOrderRepoUpdateAndGetAll(t *testing.T) {
	repo := NewInMemoryOrderRepo()
	created, _ := repo.Add(context.Background(), order.Order{Customer: "Petr", Address: "Old"})

	created.Address = "New"
	if err := repo.Update(context.Background(), created); err != nil {
		t.Fatalf("expected no update error, got %v", err)
	}

	all, err := repo.GetAll(context.Background())
	if err != nil {
		t.Fatalf("expected no get all error, got %v", err)
	}
	if len(all) != 1 || all[0].Address != "New" {
		t.Fatalf("unexpected orders: %+v", all)
	}
}

func TestInMemoryOrderRepoReturnsNotFound(t *testing.T) {
	repo := NewInMemoryOrderRepo()

	if _, err := repo.GetByID(context.Background(), 99); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
	if err := repo.Update(context.Background(), order.Order{ID: 99}); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
}
