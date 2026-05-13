package service

import (
	"context"
	"errors"
	"log/slog"

	"gotracker/internal/cache"
	"gotracker/internal/order"
)

// OrderRepository описывает нужные сервису операции хранилища.
type OrderRepository interface {
	Add(ctx context.Context, ord order.Order) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	GetAll(ctx context.Context) ([]order.Order, error)
	Update(ctx context.Context, ord order.Order) error
}

// OrderCache описывает операции кэша заказов.
type OrderCache interface {
	Get(ctx context.Context, id int64) (order.Order, error)
	Set(ctx context.Context, ord order.Order) error
	Delete(ctx context.Context, id int64) error
}

// OrderService инкапсулирует бизнес-операции над заказами.
type OrderService struct {
	repo  OrderRepository
	cache OrderCache
}

// NewOrderService создает сервис, работающий через переданный репозиторий.
func NewOrderService(repo OrderRepository, cache OrderCache) *OrderService {
	return &OrderService{repo: repo, cache: cache}
}

// PrintAllOrders печатает все заказы в лог.
func (s *OrderService) PrintAllOrders(ctx context.Context) {
	orders, err := s.repo.GetAll(ctx)
	if err != nil {
		slog.Error("Не удалось загрузить список заказов", "error", err)
		return
	}

	for _, val := range orders {
		slog.Info(
			"Заказ",
			"id",
			val.ID,
			"customer",
			val.Customer,
			"address",
			val.Address,
			"is_delivered",
			val.IsDelivered,
		)
	}
}

// GetByID сначала ищет заказ в кэше, затем в репозитории.
func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	if s.cache != nil {
		cached, err := s.cache.Get(ctx, id)
		switch {
		case err == nil:
			slog.Info("Заказ загружен из Redis", "id", id)
			return cached, nil
		case errors.Is(err, cache.ErrCacheMiss):
			slog.Info("Cache miss для заказа", "id", id)
		default:
			slog.Warn("Ошибка чтения из Redis", "id", id, "error", err)
		}
	}

	ord, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	if s.cache != nil {
		if err := s.cache.Set(ctx, ord); err != nil {
			slog.Warn("Не удалось сохранить заказ в Redis", "id", ord.ID, "error", err)
		}
	}

	return ord, nil
}

// AddOrder создает заказ и прогревает кэш созданной записью.
func (s *OrderService) AddOrder(ctx context.Context, ord order.Order) (order.Order, error) {
	created, err := s.repo.Add(ctx, ord)
	if err != nil {
		return order.Order{}, err
	}

	if s.cache != nil {
		if err := s.cache.Set(ctx, created); err != nil {
			slog.Warn(
				"Не удалось сохранить созданный заказ в Redis",
				"id",
				created.ID,
				"error",
				err,
			)
		}
	}

	return created, nil
}

// GetAll возвращает список всех заказов.
func (s *OrderService) GetAll(ctx context.Context) ([]order.Order, error) {
	return s.repo.GetAll(ctx)
}

// UpdateOrder обновляет заказ и refresh-ит кэш.
func (s *OrderService) UpdateOrder(ctx context.Context, ord order.Order) (order.Order, error) {
	if err := s.repo.Update(ctx, ord); err != nil {
		return order.Order{}, err
	}

	if s.cache != nil {
		if err := s.cache.Set(ctx, ord); err != nil {
			slog.Warn(
				"Не удалось обновить заказ в Redis",
				"id",
				ord.ID,
				"error",
				err,
			)
		}
	}

	return ord, nil
}
