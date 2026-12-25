ALTER TABLE order_returns ADD COLUMN auto_refund_at TIMESTAMPTZ;

CREATE INDEX order_returns_auto_refund_at_approved_idx ON order_returns (auto_refund_at) WHERE status = 2 AND auto_refund_at IS NOT NULL;
