-- +goose Up
ALTER TABLE orders ADD COLUMN activated_at TEXT;
ALTER TABLE orders ADD COLUMN expires_at TEXT;
ALTER TABLE orders ADD COLUMN renewed_at TEXT;
ALTER TABLE orders ADD COLUMN renewal_count INTEGER NOT  NULL DEFAULT 0 CHECK (renewal_count >= 0);

UPDATE orders
SET activated_at = CASE WHEN payment_status = 'paid' THEN COALESCE(published_at, updated_at) END,
    expires_at = CASE WHEN payment_status = 'paid'
                      THEN datetime(COALESCE(published_at, updated_at), '+30 days')
                      ELSE NULL END
WHERE payment_status = 'paid';

CREATE INDEX idx_orders_activation_expiry
ON orders (work_status, activated_at, expires_at);

-- +goose Down
DROP INDEX IF EXISTS idx_orders_activation_expiry;
ALTER TABLE orders DROP COLUMN renewal_count;
ALTER TABLE orders DROP COLUMN renewed_at;
ALTER TABLE orders DROP COLUMN expires_at;
ALTER TABLE orders DROP COLUMN activated_at;
