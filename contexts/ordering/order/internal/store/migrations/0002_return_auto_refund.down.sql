DROP INDEX order_returns_auto_refund_at_approved_idx;
ALTER TABLE order_returns DROP COLUMN auto_refund_at;
