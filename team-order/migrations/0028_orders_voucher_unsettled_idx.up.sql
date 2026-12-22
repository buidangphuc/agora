CREATE INDEX CONCURRENTLY IF NOT EXISTS orders_voucher_unsettled_idx ON orders (updated_at, id) WHERE voucher_settle_state <> 0;
