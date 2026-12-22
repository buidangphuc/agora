ALTER TABLE payout_requests DROP COLUMN IF EXISTS resolved_at;
ALTER TABLE payout_requests DROP COLUMN IF EXISTS resolved_by;
ALTER TABLE payout_requests DROP COLUMN IF EXISTS resolution_reason;
ALTER TABLE payout_requests DROP COLUMN IF EXISTS idempotency_key;
