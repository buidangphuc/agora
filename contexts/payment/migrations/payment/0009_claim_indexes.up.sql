DROP INDEX provider_receipts_open_idx;
CREATE INDEX provider_receipts_open_idx ON provider_receipts (status, next_try_at);

DROP INDEX provider_refunds_due_idx;
CREATE INDEX provider_refunds_due_idx ON provider_refunds (status, next_try_at, id);
