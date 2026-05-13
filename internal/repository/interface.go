package repository

import (
	"context"

	"gotracker/internal/order"
)

// OrderRepository описывает контракт хранилища заказов.
type OrderRepository interface {
	Add(ctx context.Context, ord order.Order) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	GetAll(ctx context.Context) ([]order.Order, error)
	Update(ctx context.Context, ord order.Order) error
}
