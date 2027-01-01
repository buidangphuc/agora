CREATE TABLE cash_debts (
    undo_id   TEXT PRIMARY KEY REFERENCES payment_undos (undo_id),
    order_id  TEXT NOT NULL,
    seller_id TEXT NOT NULL CHECK (seller_id <> ''),
    amount    BIGINT NOT NULL CHECK (amount > 0),
    opened_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ
);
CREATE INDEX cash_debts_open_idx ON cash_debts (seller_id) INCLUDE (amount) WHERE closed_at IS NULL;
