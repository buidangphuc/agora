ALTER TABLE orders ADD COLUMN IF NOT EXISTS voucher_settle_state SMALLINT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS orders_voucher_unsettled_idx ON orders (updated_at) WHERE voucher_settle_state <> 0;
