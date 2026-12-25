ALTER TABLE orders
    ADD COLUMN direct_refunded_amount BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT orders_direct_refunded_amount_check CHECK (direct_refunded_amount >= 0);

CREATE TABLE order_direct_refunds (
    refund_key  TEXT PRIMARY KEY,
    order_id    TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    amount      BIGINT NOT NULL,
    refunded_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_direct_refunds_amount_check CHECK (amount > 0)
);

CREATE INDEX order_direct_refunds_order_idx ON order_direct_refunds (order_id);
