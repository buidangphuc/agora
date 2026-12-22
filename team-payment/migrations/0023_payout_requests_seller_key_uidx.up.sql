CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS uq_payout_requests_seller_key ON payout_requests (seller_id, idempotency_key);
