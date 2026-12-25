CREATE TABLE notifications (
    id         VARCHAR(64) PRIMARY KEY,
    user_id    VARCHAR(64) NOT NULL,
    title      VARCHAR(255) NOT NULL,
    body       TEXT NOT NULL,
    type       INT NOT NULL DEFAULT 0,
    link_url   VARCHAR(512) NOT NULL DEFAULT '',
    is_read    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_notifications_user_id ON notifications (user_id, created_at DESC);

CREATE TABLE alert_subscriptions (
    id         VARCHAR(64) PRIMARY KEY,
    user_id    VARCHAR(64) NOT NULL,
    listing_id VARCHAR(64) NOT NULL,
    type       INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_alert_sub_user_listing_type ON alert_subscriptions (user_id, listing_id, type);
CREATE INDEX idx_alert_sub_listing_type ON alert_subscriptions (listing_id, type);

CREATE TABLE notification_prefs (
    user_id    VARCHAR(64) PRIMARY KEY,
    prefs      JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE processed_events (
    consumer     TEXT NOT NULL,
    event_id     TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (consumer, event_id)
);

CREATE TABLE listing_last_seen (
    listing_id TEXT PRIMARY KEY,
    price      BIGINT,
    stock      INT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE listing_low_stock_state (
    listing_id TEXT PRIMARY KEY,
    seller_id  TEXT NOT NULL,
    title      TEXT NOT NULL DEFAULT '',
    low        BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE listing_decision_seen (
    listing_id TEXT PRIMARY KEY,
    decided_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE mock_mails (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    to_address TEXT NOT NULL,
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mock_mails_user_id ON mock_mails (user_id);
CREATE INDEX idx_mock_mails_created_at ON mock_mails (created_at);
