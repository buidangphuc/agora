CREATE TABLE chat_threads (
    id                  VARCHAR(64)  PRIMARY KEY,
    buyer_id            VARCHAR(64)  NOT NULL,
    seller_id           VARCHAR(64)  NOT NULL,
    listing_id          VARCHAR(64)  NOT NULL DEFAULT '',
    listing_title       VARCHAR(255) NOT NULL DEFAULT '',
    listing_image_url   TEXT         NOT NULL DEFAULT '',
    last_message_text   TEXT         NOT NULL DEFAULT '',
    last_message_at     TIMESTAMPTZ,
    unread_count_buyer  INT          NOT NULL DEFAULT 0,
    unread_count_seller INT          NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_chat_threads_parties UNIQUE (buyer_id, seller_id, listing_id)
);
CREATE INDEX idx_chat_threads_buyer ON chat_threads (buyer_id, updated_at DESC);
CREATE INDEX idx_chat_threads_seller ON chat_threads (seller_id, updated_at DESC);

CREATE TABLE chat_messages (
    id           VARCHAR(64)  PRIMARY KEY,
    thread_id    VARCHAR(64)  NOT NULL REFERENCES chat_threads (id) ON DELETE CASCADE,
    sender_id    VARCHAR(64)  NOT NULL,
    sender_name  VARCHAR(128) NOT NULL DEFAULT '',
    content      TEXT         NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    message_type INT          NOT NULL DEFAULT 0,
    listing_id   VARCHAR(64)  NOT NULL DEFAULT '',
    payload      TEXT         NOT NULL DEFAULT ''
);
CREATE INDEX idx_chat_messages_thread ON chat_messages (thread_id, created_at);

CREATE TABLE quick_replies (
    id         VARCHAR(64) PRIMARY KEY,
    seller_id  VARCHAR(64) NOT NULL,
    body       TEXT        NOT NULL,
    sort_order INT         NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_quick_replies_seller ON quick_replies (seller_id, sort_order);

CREATE TABLE chat_outbox_events (
    event_id       TEXT        PRIMARY KEY,
    aggregate_type TEXT        NOT NULL,
    aggregate_id   TEXT        NOT NULL,
    event_type     TEXT        NOT NULL,
    payload        BYTEA       NOT NULL,
    request_id     TEXT        NOT NULL DEFAULT '',
    status         TEXT        NOT NULL DEFAULT 'pending',
    attempts       INT         NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    topic          TEXT,
    traceparent    TEXT,
    seq            BIGSERIAL
);
CREATE INDEX chat_outbox_events_agg_idx ON chat_outbox_events (aggregate_type, aggregate_id, seq)
    WHERE status <> 'published';
CREATE INDEX chat_outbox_events_pending_idx ON chat_outbox_events (seq)
    WHERE status = 'pending';
CREATE INDEX chat_outbox_events_status_idx ON chat_outbox_events (status);
CREATE INDEX idx_chat_outbox_aggregate ON chat_outbox_events (aggregate_id, created_at);
