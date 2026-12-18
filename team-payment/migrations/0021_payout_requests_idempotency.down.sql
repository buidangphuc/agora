DROP INDEX IF EXISTS uq_payout_requests_seller_key;

ALTER TABLE payout_requests DROP COLUMN IF EXISTS resolved_at;
ALTER TABLE payout_requests DROP COLUMN IF EXISTS resolution_reason;
ALTER TABLE payout_requests DROP COLUMN IF EXISTS idempotency_key;
