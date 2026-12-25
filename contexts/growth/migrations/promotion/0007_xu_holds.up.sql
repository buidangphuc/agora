CREATE TABLE xu_holds (
    order_id    TEXT PRIMARY KEY,
    checkout_id TEXT NOT NULL,
    user_id     TEXT NOT NULL,
    amount      BIGINT NOT NULL,
    returned    BIGINT NOT NULL DEFAULT 0,
    state       TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_holds_amount_check CHECK (amount > 0),
    CONSTRAINT xu_holds_returned_check CHECK (returned >= 0 AND returned <= amount),
    CONSTRAINT xu_holds_state_check CHECK (state IN ('HELD', 'BOUND', 'CLOSED'))
);

CREATE INDEX xu_holds_checkout_idx ON xu_holds (checkout_id);
CREATE INDEX xu_holds_user_idx ON xu_holds (user_id) WHERE user_id <> '';
CREATE INDEX xu_holds_held_idx ON xu_holds (expires_at) WHERE state = 'HELD';

CREATE TABLE xu_hold_lots (
    order_id TEXT NOT NULL REFERENCES xu_holds (order_id) ON DELETE CASCADE,
    lot_id   TEXT NOT NULL REFERENCES xu_lots (id) ON DELETE CASCADE,
    amount   BIGINT NOT NULL,
    returned BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (order_id, lot_id),
    CONSTRAINT xu_hold_lots_amount_check CHECK (amount > 0),
    CONSTRAINT xu_hold_lots_returned_check CHECK (returned >= 0 AND returned <= amount)
);

CREATE INDEX xu_hold_lots_lot_idx ON xu_hold_lots (lot_id);
