DROP TABLE order_undos;

UPDATE order_returns r SET status = CASE WHEN (SELECT o.paid_at FROM orders o WHERE o.id = r.order_id) IS NULL THEN 5 ELSE 4 END
WHERE status = 6;

ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_amounts_check,
    DROP COLUMN reason_code, DROP COLUMN goods_amount, DROP COLUMN shipping_amount,
    ADD COLUMN cash_part      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN xu_part        BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN voucher_part   BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN valued_at      TIMESTAMPTZ,
    ADD COLUMN xu_return_owed BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE order_returns
    ADD CONSTRAINT order_returns_parts_check CHECK (
        cash_part >= 0 AND xu_part >= 0 AND voucher_part >= 0
        AND (valued_at IS NULL OR cash_part + xu_part = refund_amount)
    ),
    ADD CONSTRAINT order_returns_valued_status_check CHECK (valued_at IS NULL OR status IN (2, 5));

CREATE INDEX order_returns_settled_outside_idx ON order_returns (seller_id, status_changed_at) WHERE status = 5;
CREATE INDEX order_returns_unvalued_approved_idx ON order_returns (status_changed_at) WHERE status = 2 AND valued_at IS NULL;
CREATE INDEX order_returns_xu_return_owed_idx ON order_returns (id) WHERE xu_return_owed;

ALTER TABLE orders
    DROP CONSTRAINT orders_undone_check,
    DROP COLUMN goods_paid, DROP COLUMN shipping_paid, DROP COLUMN undone_goods, DROP COLUMN undone_shipping;
