CREATE INDEX idx_payout_requests_status_created ON payout_requests (status, created_at, id);
