ALTER TABLE order_returns ADD COLUMN status_changed_at TIMESTAMPTZ NOT NULL DEFAULT now();
UPDATE order_returns SET status_changed_at = updated_at;

CREATE INDEX order_returns_settled_outside_idx ON order_returns (seller_id, status_changed_at) WHERE status = 5;

CREATE TABLE seller_cod_flags (
    id              TEXT PRIMARY KEY,
    seller_id       TEXT NOT NULL,
    settled_count   INT NOT NULL,
    delivered_count INT NOT NULL,
    window_start    TIMESTAMPTZ NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at     TIMESTAMPTZ,
    resolved_by     TEXT NOT NULL DEFAULT '',
    outcome         TEXT,
    note            TEXT NOT NULL DEFAULT '',
    CONSTRAINT seller_cod_flags_state_check CHECK (
        (status = 'open' AND resolved_at IS NULL AND outcome IS NULL)
        OR (status = 'resolved' AND resolved_at IS NOT NULL AND outcome IS NOT NULL AND outcome IN ('dismissed', 'actioned')))
);

CREATE UNIQUE INDEX seller_cod_flags_one_open_idx ON seller_cod_flags (seller_id) WHERE status = 'open';
CREATE INDEX seller_cod_flags_seller_resolved_idx ON seller_cod_flags (seller_id, resolved_at);
CREATE INDEX seller_cod_flags_queue_idx ON seller_cod_flags (status, created_at, id);
