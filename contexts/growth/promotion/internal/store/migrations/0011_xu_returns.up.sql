CREATE TABLE xu_returns (
    order_id   TEXT NOT NULL REFERENCES xu_holds (order_id) ON DELETE CASCADE,
    refund_key TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    returned   BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (order_id, refund_key),
    CONSTRAINT xu_returns_amount_check CHECK (amount > 0 AND returned >= 0 AND returned <= amount)
);

CREATE INDEX xu_entries_created_idx ON xu_entries (created_at);
