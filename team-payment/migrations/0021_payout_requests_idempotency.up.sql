ALTER TABLE payout_requests ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(64) NULL;
ALTER TABLE payout_requests ADD COLUMN IF NOT EXISTS resolution_reason VARCHAR(200) NULL;
ALTER TABLE payout_requests ADD COLUMN IF NOT EXISTS resolved_at TIMESTAMPTZ NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_requests_seller_key ON payout_requests (seller_id, idempotency_key);
