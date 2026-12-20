CREATE INDEX CONCURRENTLY IF NOT EXISTS voucher_reservations_live_idx ON voucher_reservations (voucher_id) WHERE status = 'reserved';
