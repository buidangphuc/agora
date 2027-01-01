ALTER TABLE order_undos
    ADD COLUMN version          INT NOT NULL DEFAULT 1,
    ADD COLUMN booking_state_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE order_returns
    ADD COLUMN reject_code TEXT NOT NULL DEFAULT '';
ALTER TABLE orders
    ADD COLUMN buyer_erased  BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN seller_erased BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX order_undos_booking_open_idx ON order_undos (booking_state, booking_state_at, id) WHERE booking_state <> 'booked';
CREATE INDEX order_undos_owed_idx ON order_undos (money_state, money_state_at, id) WHERE money_state IN ('seller_owes', 'seller_owes_ruled');
