CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS payment_transactions_open_order_uidx ON payment_transactions (order_id) WHERE status <> 6;
