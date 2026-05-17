package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gotracker/internal/health"
	"gotracker/internal/order"
)

type orderServiceStub struct {
	getAllFunc func(context.Context) ([]order.Order, error)
	getByID    func(context.Context, int64) (order.Order, error)
	addFunc    func(context.Context, order.Order) (order.Order, error)
	updateFunc func(context.Context, order.Order) (order.Order, error)
}

type healthCheckerStub struct {
	checkFunc func(context.Context) health.Result
}

const (
	validCreateOrderJSON = `{"name":"Petya","address":"Lenina","is_delivered":false}`
	validUpdateOrderJSON = `{"name":"Petya","address":"Pushkina","is_delivered":true}`
)

func (s *orderServiceStub) GetAll(ctx context.Context) ([]order.Order, error) {
	return s.getAllFunc(ctx)
}

func (s *orderServiceStub) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.getByID(ctx, id)
}

func (s *orderServiceStub) AddOrder(ctx context.Context, ord order.Order) (order.Order, error) {
	return s.addFunc(ctx, ord)
}

func (s *orderServiceStub) UpdateOrder(ctx context.Context, ord order.Order) (order.Order, error) {
	return s.updateFunc(ctx, ord)
}

func (s *healthCheckerStub) Check(ctx context.Context) health.Result {
	return s.checkFunc(ctx)
}

func newOrderServiceStub() *orderServiceStub {
	return &orderServiceStub{
		getAllFunc: func(context.Context) ([]order.Order, error) {
			return nil, nil
		},
		getByID: func(context.Context, int64) (order.Order, error) {
			return order.Order{}, nil
		},
		addFunc: func(context.Context, order.Order) (order.Order, error) {
			return order.Order{}, nil
		},
		updateFunc: func(context.Context, order.Order) (order.Order, error) {
			return order.Order{}, nil
		},
	}
}

func newHealthCheckerStub() *healthCheckerStub {
	return &healthCheckerStub{
		checkFunc: func(context.Context) health.Result {
			return health.Result{
				Status: health.StatusOK,
				Checks: map[string]string{
					"db":    health.StatusOK,
					"redis": health.StatusOK,
				},
			}
		},
	}
}

func newHandlerWithStub(configure func(*orderServiceStub)) *Handler {
	stub := newOrderServiceStub()
	healthStub := newHealthCheckerStub()
	if configure != nil {
		configure(stub)
	}
	return NewHandler(stub, healthStub)
}

func newNoopHandler() *Handler {
	return newHandlerWithStub(nil)
}

func TestHandleCreateReturnsCreatedOrder(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.addFunc = func(_ context.Context, ord order.Order) (order.Order, error) {
			ord.ID = 42
			return ord, nil
		}
	})

	req := httptest.NewRequest(
		http.MethodPost,
		ordersPath,
		strings.NewReader(validCreateOrderJSON),
	)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"id":42`) {
		t.Fatalf("expected response with id 42, got %s", rec.Body.String())
	}
}

func TestHandleGetByIDReturnsOrder(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.getByID = func(_ context.Context, id int64) (order.Order, error) {
			return order.Order{ID: id, Customer: "Petya"}, nil
		}
	})

	req := httptest.NewRequest(http.MethodGet, ordersPath+"/7", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"id":7`) {
		t.Fatalf("expected response with id 7, got %s", rec.Body.String())
	}
}

func TestHandleHealthReturnsOK(t *testing.T) {
	handler := NewHandler(newOrderServiceStub(), newHealthCheckerStub())

	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("expected ok health response, got %s", rec.Body.String())
	}
}

func TestHandleHealthReturnsServiceUnavailableWhenDatabaseFails(t *testing.T) {
	handler := NewHandler(newOrderServiceStub(), &healthCheckerStub{
		checkFunc: func(context.Context) health.Result {
			return health.Result{
				Status: health.StatusUnhealthy,
				Checks: map[string]string{
					"db":    "db down",
					"redis": health.StatusOK,
				},
				Error: "db: db down",
			}
		},
	})

	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"db":"db down"`) {
		t.Fatalf("expected db error in response, got %s", rec.Body.String())
	}
}

func TestHandleHealthReturnsServiceUnavailableWhenRedisFails(t *testing.T) {
	handler := NewHandler(newOrderServiceStub(), &healthCheckerStub{
		checkFunc: func(context.Context) health.Result {
			return health.Result{
				Status: health.StatusUnhealthy,
				Checks: map[string]string{
					"db":    health.StatusOK,
					"redis": "redis timeout",
				},
				Error: "redis: redis timeout",
			}
		},
	})

	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"redis":"redis timeout"`) {
		t.Fatalf("expected redis error in response, got %s", rec.Body.String())
	}
}

func TestHandleUpdateUsesPathID(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.updateFunc = func(_ context.Context, ord order.Order) (order.Order, error) {
			if ord.ID != 9 {
				t.Fatalf("expected id 9 from path, got %d", ord.ID)
			}
			return ord, nil
		}
	})

	req := httptest.NewRequest(
		http.MethodPut,
		ordersPath+"/9",
		strings.NewReader(validUpdateOrderJSON),
	)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"id":9`) {
		t.Fatalf("expected response with id 9, got %s", rec.Body.String())
	}
}

func TestHandleGetByIDReturnsNotFound(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.getByID = func(context.Context, int64) (order.Order, error) {
			return order.Order{}, order.ErrOrderNotFound
		}
	})

	req := httptest.NewRequest(http.MethodGet, ordersPath+"/404", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandleCreateRejectsBadJSON(t *testing.T) {
	handler := newNoopHandler()

	req := httptest.NewRequest(http.MethodPost, ordersPath, strings.NewReader(`{"name":123}`))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandleGetAllReturnsServerError(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.getAllFunc = func(context.Context) ([]order.Order, error) {
			return nil, errors.New("db down")
		}
	})

	req := httptest.NewRequest(http.MethodGet, ordersPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestServeHTTPRootReturnsWelcomeMessage(t *testing.T) {
	handler := newNoopHandler()

	req := httptest.NewRequest(http.MethodGet, rootPath, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Добро пожаловать") {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestServeHTTPReturnsNotFoundForUnknownRoute(t *testing.T) {
	handler := newNoopHandler()

	req := httptest.NewRequest(http.MethodDelete, ordersPath, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandleGetByIDRejectsInvalidID(t *testing.T) {
	handler := newNoopHandler()

	req := httptest.NewRequest(http.MethodGet, ordersPath+"/abc", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandleUpdateReturnsNotFound(t *testing.T) {
	handler := newHandlerWithStub(func(stub *orderServiceStub) {
		stub.updateFunc = func(context.Context, order.Order) (order.Order, error) {
			return order.Order{}, order.ErrOrderNotFound
		}
	})

	req := httptest.NewRequest(
		http.MethodPut,
		ordersPath+"/9",
		strings.NewReader(validUpdateOrderJSON),
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDecodeOrderRequestRejectsTrailingJSON(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		ordersPath,
		strings.NewReader(validCreateOrderJSON+`{"x":1}`),
	)

	if _, err := decodeOrderRequest(req); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestDecodeOrderRequestRejectsMissingFields(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		ordersPath,
		strings.NewReader(`{"name":"","address":"","is_delivered":false}`),
	)

	if _, err := decodeOrderRequest(req); err == nil {
		t.Fatal("expected missing field error")
	}
}

func TestOrderIDFromPathRejectsInvalidPath(t *testing.T) {
	if _, err := orderIDFromPath("/wrong/7"); err == nil {
		t.Fatal("expected invalid path error")
	}
}
