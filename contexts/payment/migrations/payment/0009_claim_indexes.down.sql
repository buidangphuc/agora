DROP INDEX provider_refunds_due_idx;
CREATE INDEX provider_refunds_due_idx ON provider_refunds (next_try_at) WHERE status IN ('REQUESTED', 'SENT');

DROP INDEX provider_receipts_open_idx;
CREATE INDEX provider_receipts_open_idx ON provider_receipts (next_try_at) WHERE status = 'RECEIVED';
