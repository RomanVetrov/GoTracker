package order

import "errors"

// ErrOrderNotFound возвращается, когда заказ не найден.
var ErrOrderNotFound = errors.New("заказ не найден")

// ErrOrderAlreadyExists возвращается, когда создается заказ с уже занятым ID.
var ErrOrderAlreadyExists = errors.New("заказ с таким ID уже существует")

// Order описывает заказ в доменной модели и при сериализации.
type Order struct {
	ID          int64  `json:"id" db:"id"`
	Customer    string `json:"name" db:"customer"`
	Address     string `json:"address" db:"address"`
	IsDelivered bool   `json:"is_delivered" db:"is_delivered"`
}

// Переводит заказ в состояние "доставлен".
func (o *Order) MarkDelivered() {
	o.IsDelivered = true
}
