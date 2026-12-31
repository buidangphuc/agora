CREATE TABLE parcels (
    code              TEXT PRIMARY KEY,
    direction         TEXT        NOT NULL,
    order_id          TEXT        NOT NULL,
    return_id         TEXT        NOT NULL DEFAULT '',
    buyer_id          TEXT        NOT NULL,
    seller_id         TEXT        NOT NULL,
    shop_id           TEXT        NOT NULL,
    state             TEXT        NOT NULL,
    version           BIGINT      NOT NULL,
    attempts          INTEGER     NOT NULL DEFAULT 0,
    from_province     INTEGER     NOT NULL,
    to_province       INTEGER     NOT NULL,
    amount_to_collect BIGINT      NOT NULL,
    goods_value       BIGINT      NOT NULL,
    currency          TEXT        NOT NULL,
    promised_at       TIMESTAMPTZ,
    last_moved_at     TIMESTAMPTZ NOT NULL,
    delivered_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL,
    CONSTRAINT parcels_state_check CHECK (state IN ('awaiting_pickup', 'picked_up', 'in_transit', 'out_for_delivery', 'delivered', 'delivery_failed', 'returning', 'returned', 'cancelled', 'lost', 'damaged')),
    CONSTRAINT parcels_direction_check CHECK (direction IN ('to_buyer', 'to_shop')),
    CONSTRAINT parcels_amounts_check CHECK (amount_to_collect >= 0 AND goods_value >= 0)
);
CREATE UNIQUE INDEX parcels_one_to_buyer ON parcels (order_id) WHERE direction = 'to_buyer';
CREATE UNIQUE INDEX parcels_one_per_return ON parcels (return_id) WHERE direction = 'to_shop';
CREATE INDEX parcels_by_order ON parcels (order_id);
CREATE INDEX parcels_newest ON parcels (created_at DESC, code);
CREATE INDEX parcels_by_state ON parcels (state, last_moved_at);
CREATE INDEX parcels_by_shop ON parcels (shop_id, created_at DESC);
CREATE INDEX parcels_by_buyer ON parcels (buyer_id);
CREATE INDEX parcels_by_seller ON parcels (seller_id);

CREATE TABLE parcel_events (
    event_id    TEXT PRIMARY KEY,
    parcel_code TEXT        NOT NULL REFERENCES parcels (code),
    version     BIGINT      NOT NULL,
    state       TEXT        NOT NULL,
    reason      TEXT        NOT NULL DEFAULT '',
    note        TEXT        NOT NULL DEFAULT '',
    actor_id    TEXT        NOT NULL DEFAULT '',
    request_key TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT parcel_events_state_check CHECK (state IN ('awaiting_pickup', 'picked_up', 'in_transit', 'out_for_delivery', 'delivered', 'delivery_failed', 'returning', 'returned', 'cancelled', 'lost', 'damaged')),
    CONSTRAINT parcel_events_reason_check CHECK (reason IN ('', 'no_answer', 'refused', 'wrong_address', 'rescheduled', 'pickup_failed', 'other')),
    CONSTRAINT parcel_events_note_check CHECK (char_length(note) <= 200),
    CONSTRAINT parcel_events_version_key UNIQUE (parcel_code, version),
    CONSTRAINT parcel_events_request_key UNIQUE (parcel_code, request_key)
);

CREATE INDEX parcel_events_by_actor ON parcel_events (actor_id) WHERE actor_id <> '';

CREATE TABLE cod_cash (
    parcel_code  TEXT PRIMARY KEY REFERENCES parcels (code),
    amount       BIGINT      NOT NULL CHECK (amount > 0),
    collected_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE erased_users (
    user_hash TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE processed_events (
    event_id     TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX processed_events_at ON processed_events (processed_at);

CREATE TABLE outbox_events (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT        NOT NULL,
    aggregate_id   TEXT        NOT NULL,
    event_type     TEXT        NOT NULL,
    payload        BYTEA       NOT NULL,
    topic          TEXT,
    request_id     TEXT        NOT NULL DEFAULT '',
    traceparent    TEXT,
    seq            BIGSERIAL,
    status         TEXT        NOT NULL DEFAULT 'pending',
    attempts       INT         NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX outbox_events_status_idx ON outbox_events (status);
CREATE INDEX outbox_events_agg_idx ON outbox_events (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX outbox_events_pending_idx ON outbox_events (seq) WHERE status = 'pending';
