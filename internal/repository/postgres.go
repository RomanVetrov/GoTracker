package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"gotracker/internal/order"
	"gotracker/internal/queue"

	"github.com/jmoiron/sqlx"
)

// PostgresOrderRepo работает с заказами и outbox в PostgreSQL.
type PostgresOrderRepo struct {
	db *sqlx.DB
}

// NewPostgresOrderRepo создает PostgreSQL-репозиторий заказов.
func NewPostgresOrderRepo(db *sqlx.DB) *PostgresOrderRepo {
	return &PostgresOrderRepo{db: db}
}

// Add сохраняет заказ и outbox-событие в одной транзакции.
func (r *PostgresOrderRepo) Add(
	ctx context.Context,
	ord order.Order,
) (created order.Order, err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	query := `INSERT INTO orders (customer, address, is_delivered)
		VALUES ($1, $2, $3)
		RETURNING id, customer, address, is_delivered`
	if err = tx.GetContext(
		ctx,
		&created,
		query,
		ord.Customer,
		ord.Address,
		ord.IsDelivered,
	); err != nil {
		return order.Order{}, err
	}

	event, err := queue.NewOrderCreatedEvent(created)
	if err != nil {
		return order.Order{}, err
	}

	if _, err = tx.ExecContext(
		ctx,
		`INSERT INTO outbox_events (topic, message_key, payload)
		 VALUES ($1, $2, $3::jsonb)`,
		event.Topic,
		event.MessageKey,
		event.Payload,
	); err != nil {
		return order.Order{}, err
	}

	err = tx.Commit()
	return created, err
}

// GetByID читает один заказ по ID.
func (r *PostgresOrderRepo) GetByID(ctx context.Context, id int64) (order.Order, error) {
	var ord order.Order
	query := `SELECT id, customer, address, is_delivered FROM orders WHERE id = $1`
	err := r.db.GetContext(ctx, &ord, query, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ord, order.ErrOrderNotFound
	}
	return ord, err
}

// Update обновляет существующий заказ.
func (r *PostgresOrderRepo) Update(ctx context.Context, ord order.Order) error {
	query := `UPDATE orders
		SET customer = :customer,
		    address = :address,
		    is_delivered = :is_delivered
		WHERE id = :id`
	result, err := r.db.NamedExecContext(ctx, query, ord)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return order.ErrOrderNotFound
	}
	return nil
}

// GetAll возвращает все заказы в порядке ID.
func (r *PostgresOrderRepo) GetAll(ctx context.Context) ([]order.Order, error) {
	query := `SELECT id, customer, address, is_delivered FROM orders ORDER BY id`
	var orders []order.Order
	if err := r.db.SelectContext(ctx, &orders, query); err != nil {
		return nil, err
	}
	return orders, nil
}

// ProcessPendingOutbox вычитывает pending-события и передает их обработчику.
func (r *PostgresOrderRepo) ProcessPendingOutbox(
	ctx context.Context,
	limit int,
	handler func(
		context.Context,
		queue.OutboxEvent,
	) error,
) (err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var batch []queue.OutboxEvent
	err = tx.SelectContext(
		ctx,
		&batch,
		`SELECT id, topic, message_key, payload, created_at, published_at, attempts, last_error
		 FROM outbox_events
		 WHERE published_at IS NULL
		 ORDER BY id
		 FOR UPDATE SKIP LOCKED
		 LIMIT $1`,
		limit,
	)
	if err != nil {
		return err
	}

	for _, event := range batch {
		handlerErr := handler(ctx, event)
		if handlerErr != nil {
			if err = r.markOutboxFailure(ctx, tx, event.ID, handlerErr.Error()); err != nil {
				return err
			}
			continue
		}

		if err = r.markOutboxPublished(ctx, tx, event.ID); err != nil {
			return err
		}
	}

	err = tx.Commit()
	return err
}

// markOutboxPublished помечает событие как успешно отправленное.
func (r *PostgresOrderRepo) markOutboxPublished(ctx context.Context, tx *sqlx.Tx, id int64) error {
	_, err := tx.ExecContext(
		ctx,
		`UPDATE outbox_events
		 SET published_at = NOW(),
		     attempts = attempts + 1,
		     last_error = NULL
		 WHERE id = $1`,
		id,
	)
	return err
}

// markOutboxFailure сохраняет неудачную попытку отправки события.
func (r *PostgresOrderRepo) markOutboxFailure(
	ctx context.Context,
	tx *sqlx.Tx,
	id int64,
	lastErr string,
) error {
	_, err := tx.ExecContext(
		ctx,
		`UPDATE outbox_events
		 SET attempts = attempts + 1,
		     last_error = $2
		 WHERE id = $1`,
		id,
		lastErr,
	)
	if err != nil {
		return fmt.Errorf("mark outbox failure: %w", err)
	}
	return nil
}
