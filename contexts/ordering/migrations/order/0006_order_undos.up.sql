ALTER TABLE orders
    ADD COLUMN goods_paid      BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN shipping_paid   BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN undone_goods    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN undone_shipping BIGINT NOT NULL DEFAULT 0;
UPDATE orders SET shipping_paid = LEAST(shipping_fee, total_amount + xu_amount),
                  goods_paid    = total_amount + xu_amount - LEAST(shipping_fee, total_amount + xu_amount)
WHERE goods_paid = 0 AND shipping_paid = 0;
ALTER TABLE orders ADD CONSTRAINT orders_undone_check CHECK (
    undone_goods BETWEEN 0 AND goods_paid AND undone_shipping BETWEEN 0 AND shipping_paid);

ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_parts_check,
    DROP CONSTRAINT order_returns_valued_status_check;
DROP INDEX order_returns_settled_outside_idx;
DROP INDEX order_returns_unvalued_approved_idx;
DROP INDEX order_returns_xu_return_owed_idx;
ALTER TABLE order_returns
    DROP COLUMN cash_part, DROP COLUMN xu_part, DROP COLUMN voucher_part, DROP COLUMN valued_at, DROP COLUMN xu_return_owed,
    ADD COLUMN reason_code     TEXT   NOT NULL DEFAULT '',
    ADD COLUMN goods_amount    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN shipping_amount BIGINT NOT NULL DEFAULT 0;
UPDATE order_returns SET goods_amount = refund_amount, status = CASE WHEN status IN (4, 5) THEN 6 ELSE status END
WHERE goods_amount = 0;
ALTER TABLE order_returns ADD CONSTRAINT order_returns_amounts_check CHECK (
    goods_amount >= 0 AND shipping_amount >= 0 AND goods_amount + shipping_amount = refund_amount);

CREATE TABLE order_undos (
    id               TEXT PRIMARY KEY,
    order_id         TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    seq              INT NOT NULL,
    kind             TEXT NOT NULL,
    return_id        TEXT UNIQUE REFERENCES order_returns (id) ON DELETE CASCADE,
    actor            TEXT NOT NULL,
    channel          TEXT NOT NULL,
    before_value     BIGINT NOT NULL,
    value            BIGINT NOT NULL,
    goods_value      BIGINT NOT NULL,
    shipping_value   BIGINT NOT NULL,
    money            BIGINT NOT NULL,
    xu               BIGINT NOT NULL,
    platform_voucher BIGINT NOT NULL,
    all_goods_undone BOOLEAN NOT NULL,
    money_state      TEXT NOT NULL,
    money_state_at   TIMESTAMPTZ NOT NULL,
    dispute_from     TIMESTAMPTZ,
    cash_reported_at TIMESTAMPTZ,
    cash_close_note  TEXT NOT NULL DEFAULT '',
    xu_owed          BOOLEAN NOT NULL DEFAULT false,
    decided_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_undos_order_seq_key UNIQUE (order_id, seq),
    CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)),
    CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement')),
    CONSTRAINT order_undos_channel_check CHECK (channel IN ('provider', 'none') OR (channel = 'seller_cash' AND return_id IS NOT NULL)),
    CONSTRAINT order_undos_parts_check CHECK (
        LEAST(before_value, goods_value, shipping_value, money, xu, platform_voucher) >= 0
        AND value = money + xu AND value = goods_value + shipping_value),
    CONSTRAINT order_undos_money_state_check CHECK (
        money_state = 'nothing_to_send'
        OR (channel = 'provider' AND money_state = 'to_send')
        OR (channel = 'none' AND money_state = 'not_collected')
        OR (channel = 'seller_cash' AND money_state IN ('seller_owes', 'seller_says_paid', 'seller_owes_ruled', 'cash_done', 'cash_closed')))
);
CREATE INDEX order_undos_reported_idx ON order_undos (money_state_at, id) WHERE money_state = 'seller_says_paid';
CREATE INDEX order_undos_xu_owed_idx ON order_undos (id) WHERE xu_owed;
