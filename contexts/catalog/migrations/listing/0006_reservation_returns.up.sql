CREATE TABLE reservation_returns (
    reservation_id TEXT        NOT NULL REFERENCES reservations (reservation_id) ON DELETE CASCADE,
    return_key     TEXT        NOT NULL,
    quantity       INT         NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (reservation_id, return_key),
    CONSTRAINT reservation_returns_quantity_check CHECK (quantity > 0),
    CONSTRAINT reservation_returns_key_check CHECK (return_key <> '')
);

CREATE INDEX reservation_returns_key_idx ON reservation_returns (return_key);
