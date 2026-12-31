DELETE FROM order_undos WHERE kind = 'goodwill';
DELETE FROM order_returns WHERE kind = 'refund_only';

ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_kind_check,
    DROP CONSTRAINT order_undos_borne_by_check,
    DROP COLUMN borne_by,
    DROP COLUMN note,
    ADD CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id));

ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_kind_check,
    DROP COLUMN kind;

ALTER TABLE orders
    ADD COLUMN direct_refunded_amount BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT orders_direct_refunded_amount_check CHECK (direct_refunded_amount >= 0),
    ADD COLUMN xu_release_owed BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX orders_xu_release_owed_idx ON orders (updated_at, id) WHERE xu_release_owed;

CREATE TABLE order_direct_refunds (
    refund_key  TEXT PRIMARY KEY,
    order_id    TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    amount      BIGINT NOT NULL,
    refunded_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_direct_refunds_amount_check CHECK (amount > 0)
);

CREATE INDEX order_direct_refunds_order_idx ON order_direct_refunds (order_id);
