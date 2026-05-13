package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"gotracker/internal/order"
	"gotracker/internal/queue"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func newMockRepo(t *testing.T) (*PostgresOrderRepo, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	return NewPostgresOrderRepo(sqlx.NewDb(db, "sqlmock")), mock
}

func TestPostgresOrderRepoAdd(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO orders (customer, address, is_delivered)
		VALUES ($1, $2, $3)
		RETURNING id, customer, address, is_delivered`)).
		WithArgs("Petr", "Lenina", false).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "customer", "address", "is_delivered"}).
				AddRow(int64(7), "Petr", "Lenina", false),
		)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO outbox_events (topic, message_key, payload)
		 VALUES ($1, $2, $3::jsonb)`)).
		WithArgs(queue.OrdersTopic, "7", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	created, err := repo.Add(
		context.Background(),
		order.Order{Customer: "Petr", Address: "Lenina"},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if created.ID != 7 {
		t.Fatalf("expected id 7, got %d", created.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestPostgresOrderRepoAddRollsBackOnInsertError(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO orders (customer, address, is_delivered)
		VALUES ($1, $2, $3)
		RETURNING id, customer, address, is_delivered`)).
		WithArgs("Petr", "Lenina", false).
		WillReturnError(errors.New("insert failed"))
	mock.ExpectRollback()

	if _, err := repo.Add(
		context.Background(),
		order.Order{Customer: "Petr", Address: "Lenina"},
	); err == nil {
		t.Fatal("expected insert error")
	}
}

func TestPostgresOrderRepoGetByID(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, customer, address, is_delivered FROM orders WHERE id = $1`,
	)).
		WithArgs(int64(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "customer", "address", "is_delivered"}).
				AddRow(int64(5), "Ann", "Pushkina", true),
		)

	got, err := repo.GetByID(context.Background(), 5)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Customer != "Ann" || !got.IsDelivered {
		t.Fatalf("unexpected order: %+v", got)
	}
}

func TestPostgresOrderRepoGetByIDReturnsNotFound(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, customer, address, is_delivered FROM orders WHERE id = $1`,
	)).
		WithArgs(int64(5)).
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetByID(context.Background(), 5)
	if !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
}

func TestPostgresOrderRepoUpdate(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE orders
		SET customer = ?, 
		    address = ?, 
		    is_delivered = ?
		WHERE id = ?`)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.Update(context.Background(), order.Order{
		ID:          3,
		Customer:    "Petr",
		Address:     "New",
		IsDelivered: true,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestPostgresOrderRepoUpdateReturnsNotFound(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE orders
		SET customer = ?, 
		    address = ?, 
		    is_delivered = ?
		WHERE id = ?`)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.Update(context.Background(), order.Order{ID: 3})
	if !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound, got %v", err)
	}
}

func TestPostgresOrderRepoGetAll(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, customer, address, is_delivered FROM orders ORDER BY id`,
	)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "customer", "address", "is_delivered"}).
				AddRow(int64(1), "Petr", "Lenina", false).
				AddRow(int64(2), "Ann", "Pushkina", true),
		)

	orders, err := repo.GetAll(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
}

func TestPostgresOrderRepoProcessPendingOutbox(t *testing.T) {
	repo, mock := newMockRepo(t)
	now := time.Now()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, topic, message_key, payload, created_at, published_at, attempts, last_error
		 FROM outbox_events
		 WHERE published_at IS NULL
		 ORDER BY id
		 FOR UPDATE SKIP LOCKED
		 LIMIT $1`)).
		WithArgs(50).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"id", "topic", "message_key", "payload", "created_at", "published_at", "attempts", "last_error"},
			).
				AddRow(int64(1), queue.OrdersTopic, "1", []byte(`{"id":1}`), now, nil, 0, nil).
				AddRow(int64(2), queue.OrdersTopic, "2", []byte(`{"id":2}`), now, nil, 0, nil),
		)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE outbox_events
		 SET attempts = attempts + 1,
		     last_error = $2
		 WHERE id = $1`)).
		WithArgs(int64(1), "publish failed").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE outbox_events
		 SET published_at = NOW(),
		     attempts = attempts + 1,
		     last_error = NULL
		 WHERE id = $1`)).
		WithArgs(int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.ProcessPendingOutbox(context.Background(), 50, func(_ context.Context, event queue.OutboxEvent) error {
		if event.ID == 1 {
			return errors.New("publish failed")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}
