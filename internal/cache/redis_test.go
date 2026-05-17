package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"gotracker/internal/order"

	"github.com/alicebob/miniredis/v2"
)

func TestRedisCacheSetGetDelete(t *testing.T) {
	mr := miniredis.RunT(t)
	cache := NewRedisCache(mr.Addr(), time.Minute)
	t.Cleanup(func() {
		_ = cache.Close()
	})

	ord := order.Order{
		ID:          11,
		Customer:    "Petya",
		Address:     "Lenina",
		IsDelivered: true,
	}

	if err := cache.Set(context.Background(), ord); err != nil {
		t.Fatalf("expected no set error, got %v", err)
	}

	got, err := cache.Get(context.Background(), ord.ID)
	if err != nil {
		t.Fatalf("expected no get error, got %v", err)
	}
	if got != ord {
		t.Fatalf("expected %+v, got %+v", ord, got)
	}

	if err := cache.Delete(context.Background(), ord.ID); err != nil {
		t.Fatalf("expected no delete error, got %v", err)
	}

	_, err = cache.Get(context.Background(), ord.ID)
	if !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected ErrCacheMiss after delete, got %v", err)
	}
}

func TestRedisCacheGetReturnsMiss(t *testing.T) {
	mr := miniredis.RunT(t)
	cache := NewRedisCache(mr.Addr(), time.Minute)
	t.Cleanup(func() {
		_ = cache.Close()
	})

	_, err := cache.Get(context.Background(), 404)
	if !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected ErrCacheMiss, got %v", err)
	}
}

func TestRedisCacheGetReturnsUnmarshalError(t *testing.T) {
	mr := miniredis.RunT(t)
	cache := NewRedisCache(mr.Addr(), time.Minute)
	t.Cleanup(func() {
		_ = cache.Close()
	})

	if err := mr.Set("order:7", "{broken"); err != nil {
		t.Fatalf("expected no miniredis set error, got %v", err)
	}

	if _, err := cache.Get(context.Background(), 7); err == nil {
		t.Fatal("expected unmarshal error")
	}
}

func TestRedisCachePing(t *testing.T) {
	mr := miniredis.RunT(t)
	cache := NewRedisCache(mr.Addr(), time.Minute)
	t.Cleanup(func() {
		_ = cache.Close()
	})

	if err := cache.Ping(context.Background()); err != nil {
		t.Fatalf("expected no ping error, got %v", err)
	}
}
