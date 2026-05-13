package repository

import (
	"context"
	"gotracker/internal/order"
	"sync"
)

// InMemoryOrderRepo хранит заказы в памяти процесса.
type InMemoryOrderRepo struct {
	// Data содержит заказы, где ключом выступает ID заказа.
	Data   map[int64]order.Order
	nextID int64
	mx     sync.Mutex
}

// NewInMemoryOrderRepo создает in-memory репозиторий для тестов и локальных сценариев.
func NewInMemoryOrderRepo() *InMemoryOrderRepo {
	return &InMemoryOrderRepo{
		Data:   make(map[int64]order.Order),
		nextID: 1,
	}
}

// Add сохраняет заказ в памяти и назначает ему новый ID.
func (im *InMemoryOrderRepo) Add(_ context.Context, ord order.Order) (order.Order, error) {
	im.mx.Lock()
	defer im.mx.Unlock()
	ord.ID = im.nextID
	im.nextID++
	im.Data[ord.ID] = ord
	return ord, nil
}

// Update обновляет заказ в памяти по ID.
func (im *InMemoryOrderRepo) Update(_ context.Context, ord order.Order) error {
	im.mx.Lock()
	defer im.mx.Unlock()
	if _, ok := im.Data[ord.ID]; !ok {
		return order.ErrOrderNotFound
	}
	im.Data[ord.ID] = ord
	return nil
}

// GetByID возвращает заказ из памяти по ID.
func (im *InMemoryOrderRepo) GetByID(_ context.Context, id int64) (order.Order, error) {
	im.mx.Lock()
	defer im.mx.Unlock()
	if val, ok := im.Data[id]; ok {
		return val, nil
	}
	return order.Order{}, order.ErrOrderNotFound
}

// GetAll возвращает все заказы из памяти.
func (im *InMemoryOrderRepo) GetAll(_ context.Context) ([]order.Order, error) {
	im.mx.Lock()
	defer im.mx.Unlock()
	result := []order.Order{}
	for _, ord := range im.Data {
		result = append(result, ord)
	}
	return result, nil
}
