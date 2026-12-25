DROP TABLE seller_cod_flags;
DROP INDEX order_returns_settled_outside_idx;
ALTER TABLE order_returns DROP COLUMN status_changed_at;
