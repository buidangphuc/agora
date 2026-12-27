CREATE TABLE shops (
    shop_id         TEXT PRIMARY KEY,
    owner_id        TEXT        NOT NULL,
    name            TEXT        NOT NULL,
    slug            TEXT        NOT NULL,
    closed_by_owner BOOLEAN     NOT NULL DEFAULT FALSE,
    suspended       BOOLEAN     NOT NULL DEFAULT FALSE,
    suspend_reason  TEXT        NOT NULL DEFAULT '',
    province_code   INTEGER     NOT NULL,
    ward_code       TEXT        NOT NULL,
    tagline         TEXT        NOT NULL DEFAULT '',
    banner_key      TEXT        NOT NULL DEFAULT '',
    theme           TEXT        NOT NULL DEFAULT 'default',
    version         BIGINT      NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT shops_name_check CHECK (char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT shops_tagline_check CHECK (char_length(tagline) <= 120),
    CONSTRAINT shops_suspend_reason_check CHECK (char_length(suspend_reason) <= 500),
    CONSTRAINT shops_theme_check CHECK (theme IN ('default', 'dark', 'festive'))
);
CREATE UNIQUE INDEX shops_one_per_owner ON shops (owner_id);
CREATE UNIQUE INDEX shops_slug_key ON shops (slug);
CREATE INDEX shops_name_prefix ON shops (lower(name) text_pattern_ops);
CREATE INDEX shops_newest ON shops (created_at, shop_id);

CREATE TABLE erased_owners (
    owner_hash TEXT PRIMARY KEY,
    erased_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE image_deletions (
    shop_id         TEXT PRIMARY KEY,
    created_at      TIMESTAMPTZ NOT NULL,
    second_pass_at  TIMESTAMPTZ NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL,
    attempts        INTEGER     NOT NULL DEFAULT 0
);
CREATE INDEX image_deletions_due ON image_deletions (next_attempt_at);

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
