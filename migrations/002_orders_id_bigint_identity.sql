-- +goose Up
ALTER TABLE orders
    ALTER COLUMN id TYPE BIGINT;

ALTER TABLE orders
    ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;

SELECT setval(
    pg_get_serial_sequence('public.orders', 'id'),
    COALESCE((SELECT MAX(id) FROM orders), 0) + 1,
    false
);

-- +goose Down
ALTER TABLE orders
    ALTER COLUMN id DROP IDENTITY IF EXISTS;

ALTER TABLE orders
    ALTER COLUMN id TYPE INTEGER;
