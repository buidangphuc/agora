ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_money_state_check,
    ADD COLUMN booking_state          TEXT NOT NULL DEFAULT 'waiting',
    ADD COLUMN answer_version         INT NOT NULL DEFAULT 0,
    ADD COLUMN answer_code            TEXT NOT NULL DEFAULT '',
    ADD COLUMN commission_back        BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN seller_net             BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN late_money             BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN platform_voucher_goods BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN decided_event          BYTEA NOT NULL DEFAULT '',
    ADD COLUMN ask_count              INT NOT NULL DEFAULT 0,
    ADD COLUMN next_ask_at            TIMESTAMPTZ,
    ADD COLUMN updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT order_undos_booking_check CHECK (
        (booking_state IN ('waiting', 'refused') OR (booking_state = 'booked' AND answer_code = '')) AND (booking_state <> 'refused' OR answer_code <> '')),
    ADD CONSTRAINT order_undos_money_state_check CHECK (
        money_state = 'nothing_to_send'
        OR (channel = 'provider' AND money_state IN ('to_send', 'on_the_way', 'paid', 'stuck', 'paid_by_hand'))
        OR (channel = 'none' AND money_state IN ('not_collected', 'on_the_way', 'paid', 'stuck', 'paid_by_hand'))
        OR (channel = 'seller_cash' AND money_state IN ('seller_owes', 'seller_says_paid', 'seller_owes_ruled', 'cash_done', 'cash_closed')));

CREATE INDEX order_undos_next_ask_idx ON order_undos (next_ask_at, id) WHERE next_ask_at IS NOT NULL;
CREATE INDEX order_undos_unbooked_idx ON order_undos (order_id) WHERE booking_state <> 'booked';
CREATE INDEX order_undos_transfer_open_idx ON order_undos (money_state, money_state_at) WHERE money_state IN ('on_the_way', 'stuck');
CREATE INDEX order_undos_updated_idx ON order_undos (updated_at, order_id);
CREATE INDEX orders_cancelled_unreleased_idx ON orders (id) WHERE status = 5 AND returns_closed_at IS NULL;
CREATE INDEX orders_released_idx ON orders (returns_closed_at, id) WHERE returns_closed_at IS NOT NULL;
