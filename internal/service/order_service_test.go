package service

import (
	"context"
	"errors"
	"testing"

	"gotracker/internal/cache"
	"gotracker/internal/order"
)

type orderRepoStub struct {
	addFunc    func(context.Context, order.Order) (order.Order, error)
	getByID    func(context.Context, int64) (order.Order, error)
	getAllFunc func(context.Context) ([]order.Order, error)
	updateFunc func(context.Context, order.Order) error
}

func (s *orderRepoStub) Add(ctx context.Context, ord order.Order) (order.Order, error) {
	return s.addFunc(ctx, ord)
}

func (s *orderRepoStub) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.getByID(ctx, id)
}

func (s *orderRepoStub) GetAll(ctx context.Context) ([]order.Order, error) {
	return s.getAllFunc(ctx)
}

func (s *orderRepoStub) Update(ctx context.Context, ord order.Order) error {
	return s.updateFunc(ctx, ord)
}

type orderCacheStub struct {
	getFunc    func(context.Context, int64) (order.Order, error)
	setFunc    func(context.Context, order.Order) error
	deleteFunc func(context.Context, int64) error
}

func (s *orderCacheStub) Get(ctx context.Context, id int64) (order.Order, error) {
	return s.getFunc(ctx, id)
}

func (s *orderCacheStub) Set(ctx context.Context, ord order.Order) error {
	return s.setFunc(ctx, ord)
}

func (s *orderCacheStub) Delete(ctx context.Context, id int64) error {
	return s.deleteFunc(ctx, id)
}

func newOrderRepoStub() *orderRepoStub {
	return &orderRepoStub{
		addFunc: func(context.Context, order.Order) (order.Order, error) {
			return order.Order{}, nil
		},
		getByID: func(context.Context, int64) (order.Order, error) {
			return order.Order{}, nil
		},
		getAllFunc: func(context.Context) ([]order.Order, error) {
			return nil, nil
		},
		updateFunc: func(context.Context, order.Order) error {
			return nil
		},
	}
}

func newOrderCacheStub() *orderCacheStub {
	return &orderCacheStub{
		getFunc: func(context.Context, int64) (order.Order, error) {
			return order.Order{}, nil
		},
		setFunc: func(context.Context, order.Order) error {
			return nil
		},
		deleteFunc: func(context.Context, int64) error {
			return nil
		},
	}
}

func TestGetByIDUsesCacheHit(t *testing.T) {
	repoCalled := false
	repo := newOrderRepoStub()
	repo.getByID = func(context.Context, int64) (order.Order, error) {
		repoCalled = true
		return order.Order{}, errors.New("repo should not be called")
	}
	cacheStub := newOrderCacheStub()
	cacheStub.getFunc = func(context.Context, int64) (order.Order, error) {
		return order.Order{ID: 5, Customer: "Ann"}, nil
	}
	svc := NewOrderService(
		repo,
		cacheStub,
	)

	got, err := svc.GetByID(context.Background(), 5)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if repoCalled {
		t.Fatal("expected repo not to be called")
	}
	if got.ID != 5 {
		t.Fatalf("expected id 5, got %d", got.ID)
	}
}

func TestGetByIDLoadsFromRepoOnCacheMiss(t *testing.T) {
	repoCalled := false
	cacheSet := false
	repo := newOrderRepoStub()
	repo.getByID = func(context.Context, int64) (order.Order, error) {
		repoCalled = true
		return order.Order{ID: 7, Customer: "Bob"}, nil
	}
	cacheStub := newOrderCacheStub()
	cacheStub.getFunc = func(context.Context, int64) (order.Order, error) {
		return order.Order{}, cache.ErrCacheMiss
	}
	cacheStub.setFunc = func(_ context.Context, ord order.Order) error {
		cacheSet = true
		if ord.ID != 7 {
			t.Fatalf("expected cached id 7, got %d", ord.ID)
		}
		return nil
	}
	svc := NewOrderService(
		repo,
		cacheStub,
	)

	got, err := svc.GetByID(context.Background(), 7)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !repoCalled {
		t.Fatal("expected repo to be called")
	}
	if !cacheSet {
		t.Fatal("expected cache to be updated")
	}
	if got.ID != 7 {
		t.Fatalf("expected id 7, got %d", got.ID)
	}
}

func TestAddOrderCachesCreatedOrderEvenIfCacheFails(t *testing.T) {
	repo := newOrderRepoStub()
	repo.addFunc = func(_ context.Context, ord order.Order) (order.Order, error) {
		ord.ID = 9
		return ord, nil
	}
	cacheStub := newOrderCacheStub()
	cacheStub.setFunc = func(context.Context, order.Order) error {
		return errors.New("redis unavailable")
	}
	svc := NewOrderService(
		repo,
		cacheStub,
	)

	created, err := svc.AddOrder(
		context.Background(),
		order.Order{Customer: "Petr", Address: "Lenina"},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if created.ID != 9 {
		t.Fatalf("expected id 9, got %d", created.ID)
	}
}

func TestUpdateOrderRefreshesCache(t *testing.T) {
	updatedRepo := false
	cacheSet := false
	repo := newOrderRepoStub()
	repo.updateFunc = func(_ context.Context, ord order.Order) error {
		updatedRepo = true
		if ord.ID != 12 {
			t.Fatalf("expected id 12, got %d", ord.ID)
		}
		return nil
	}
	cacheStub := newOrderCacheStub()
	cacheStub.setFunc = func(_ context.Context, ord order.Order) error {
		cacheSet = true
		if ord.Address != "New" {
			t.Fatalf("expected updated address, got %s", ord.Address)
		}
		return nil
	}
	svc := NewOrderService(
		repo,
		cacheStub,
	)

	updated, err := svc.UpdateOrder(
		context.Background(),
		order.Order{ID: 12, Customer: "Petr", Address: "New"},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !updatedRepo {
		t.Fatal("expected repo update")
	}
	if !cacheSet {
		t.Fatal("expected cache refresh")
	}
	if updated.ID != 12 {
		t.Fatalf("expected id 12, got %d", updated.ID)
	}
}

func TestGetByIDContinuesAfterCacheReadError(t *testing.T) {
	repo := newOrderRepoStub()
	repo.getByID = func(context.Context, int64) (order.Order, error) {
		return order.Order{ID: 3, Customer: "Bob"}, nil
	}
	cacheStub := newOrderCacheStub()
	cacheStub.getFunc = func(context.Context, int64) (order.Order, error) {
		return order.Order{}, errors.New("redis down")
	}
	svc := NewOrderService(
		repo,
		cacheStub,
	)

	got, err := svc.GetByID(context.Background(), 3)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.ID != 3 {
		t.Fatalf("expected id 3, got %d", got.ID)
	}
}

func TestGetByIDReturnsRepositoryError(t *testing.T) {
	repo := newOrderRepoStub()
	repo.getByID = func(context.Context, int64) (order.Order, error) {
		return order.Order{}, order.ErrOrderNotFound
	}
	svc := NewOrderService(
		repo,
		nil,
	)

	_, err := svc.GetByID(context.Background(), 404)
	if !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
}

func TestAddOrderReturnsRepositoryError(t *testing.T) {
	repo := newOrderRepoStub()
	repo.addFunc = func(context.Context, order.Order) (order.Order, error) {
		return order.Order{}, errors.New("insert failed")
	}
	svc := NewOrderService(
		repo,
		nil,
	)

	if _, err := svc.AddOrder(context.Background(), order.Order{}); err == nil {
		t.Fatal("expected repository error")
	}
}

func TestGetAllPassesThroughToRepository(t *testing.T) {
	repo := newOrderRepoStub()
	repo.getAllFunc = func(context.Context) ([]order.Order, error) {
		return []order.Order{{ID: 1}, {ID: 2}}, nil
	}
	svc := NewOrderService(
		repo,
		nil,
	)

	orders, err := svc.GetAll(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
}

func TestUpdateOrderReturnsRepositoryError(t *testing.T) {
	repo := newOrderRepoStub()
	repo.updateFunc = func(context.Context, order.Order) error {
		return order.ErrOrderNotFound
	}
	svc := NewOrderService(
		repo,
		nil,
	)

	if _, err := svc.UpdateOrder(context.Background(), order.Order{ID: 5}); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
}

func TestPrintAllOrdersDoesNotPanic(t *testing.T) {
	repo := newOrderRepoStub()
	repo.getAllFunc = func(context.Context) ([]order.Order, error) {
		return []order.Order{{ID: 1, Customer: "Petr"}}, nil
	}
	svc := NewOrderService(
		repo,
		nil,
	)

	svc.PrintAllOrders(context.Background())
}
