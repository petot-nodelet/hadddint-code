-- +goose Up
ALTER TABLE orders ADD COLUMN payment_code_cents INTEGER NOT NULL DEFAULT 0
CHECK (payment_code_cents BETWEEN 0 AND 999);

CREATE INDEX idx_orders_payment_code ON orders (payment_code_cents, payment_status);

-- +goose Down
DROP INDEX IF EXISTS idx_orders_payment_code;
