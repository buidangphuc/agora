CREATE TABLE order_dispute_holds (
    dispute_id      TEXT PRIMARY KEY,
    return_id       TEXT NOT NULL REFERENCES order_returns (id) ON DELETE CASCADE,
    order_id        TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    opened_at       TIMESTAMPTZ NOT NULL,
    asked_at        TIMESTAMPTZ NOT NULL,
    confirmed_at    TIMESTAMPTZ,
    closed_at       TIMESTAMPTZ,
    close_reason    TEXT NOT NULL DEFAULT '',
    close_note      TEXT NOT NULL DEFAULT '',
    dispute_until   TIMESTAMPTZ,
    dispute_version INT NOT NULL DEFAULT 0,
    award_goods     BIGINT NOT NULL CHECK (award_goods >= 0),
    award_shipping  BIGINT NOT NULL CHECK (award_shipping >= 0),
    CONSTRAINT order_dispute_holds_close_check CHECK ((closed_at IS NULL) = (close_reason = '')),
    CONSTRAINT order_dispute_holds_reason_check CHECK (close_reason IN
        ('', 'ruled_for_buyer', 'ruled_for_seller', 'dispute_rejected', 'cash_confirmed', 'closed_by_staff')),
    CONSTRAINT order_dispute_holds_staff_check CHECK (
        (close_reason = 'closed_by_staff') = (close_note <> '')
        AND (dispute_until IS NULL OR close_reason IN ('closed_by_staff', 'dispute_rejected')))
);
CREATE UNIQUE INDEX order_dispute_holds_open_key ON order_dispute_holds (return_id) WHERE closed_at IS NULL;
CREATE INDEX order_dispute_holds_order_idx ON order_dispute_holds (order_id);
CREATE INDEX order_dispute_holds_queue_idx ON order_dispute_holds (opened_at, return_id) WHERE closed_at IS NULL;

ALTER TABLE order_returns ADD COLUMN dispute_again_until TIMESTAMPTZ;

ALTER TABLE order_undos
    ADD COLUMN awarded_value BIGINT NOT NULL DEFAULT 0 CONSTRAINT order_undos_awarded_check CHECK (awarded_value >= 0),
    ADD COLUMN ruled_at      TIMESTAMPTZ;
