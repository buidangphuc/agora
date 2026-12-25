CREATE TABLE referral_codes (
    user_id    VARCHAR(64) PRIMARY KEY,
    code       VARCHAR(32) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT referral_codes_code_upper_check CHECK (code = upper(btrim(code)))
);

CREATE TABLE referrals (
    referrer_id   VARCHAR(64) NOT NULL,
    referee_id    VARCHAR(64) NOT NULL UNIQUE,
    code          VARCHAR(32) NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status        TEXT        NOT NULL DEFAULT 'ATTRIBUTED',
    attributed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT referrals_status_check
        CHECK (status IN ('ATTRIBUTED', 'QUALIFIED', 'REWARDED', 'CAPPED'))
);
CREATE INDEX idx_referrals_referrer ON referrals (referrer_id);

CREATE TABLE referral_rewards (
    id          VARCHAR(64) PRIMARY KEY,
    user_id     VARCHAR(64) NOT NULL,
    amount      BIGINT      NOT NULL,
    reason      VARCHAR(64) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status      TEXT        NOT NULL DEFAULT 'PENDING',
    release_at  TIMESTAMPTZ NOT NULL,
    released_at TIMESTAMPTZ,
    order_id    VARCHAR(64),
    referee_id  VARCHAR(64),
    seller_id   VARCHAR(64),
    order_total BIGINT,
    signals     TEXT[]      NOT NULL DEFAULT '{}',
    resolution  TEXT        NOT NULL DEFAULT '',
    resolved_by TEXT        NOT NULL DEFAULT '',
    resolved_at TIMESTAMPTZ,
    note        TEXT        NOT NULL DEFAULT '',
    CONSTRAINT referral_rewards_reason_check
        CHECK (reason IN ('invitee_first_order')),
    CONSTRAINT referral_rewards_status_check
        CHECK (status IN ('PENDING', 'HELD', 'RELEASED', 'VOID')),
    CONSTRAINT referral_rewards_signals_check
        CHECK (signals <@ ARRAY['self_shop', 'same_shop', 'signup_burst', 'small_order'] AND (status <> 'HELD' OR cardinality(signals) > 0)),
    CONSTRAINT referral_rewards_resolution_check
        CHECK (resolution IN ('', 'RELEASE', 'VOID') AND (resolution = '') = (resolved_at IS NULL))
);
CREATE INDEX idx_referral_rewards_user ON referral_rewards (user_id, created_at DESC);
CREATE UNIQUE INDEX uq_referral_rewards_order ON referral_rewards (order_id) WHERE order_id IS NOT NULL;
CREATE INDEX idx_referral_rewards_status_release ON referral_rewards (status, release_at);
CREATE INDEX idx_referral_rewards_user_released ON referral_rewards (user_id, released_at);
CREATE INDEX idx_referral_rewards_reviewed ON referral_rewards (status, created_at DESC, id DESC) WHERE cardinality(signals) > 0;
CREATE INDEX idx_referral_rewards_seller ON referral_rewards (seller_id);
CREATE INDEX idx_referral_rewards_resolver ON referral_rewards (resolved_by) WHERE resolved_by <> '';

CREATE TABLE referral_accounts (
    user_id       VARCHAR(64) PRIMARY KEY,
    registered_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE referral_buyer_orders (
    buyer_id           VARCHAR(64) PRIMARY KEY,
    first_completed_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE referral_processed_events (
    event_id     TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_referral_processed_events_at ON referral_processed_events (processed_at);

CREATE TABLE referral_erased_users (
    user_hmac TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE referral_outbox_events (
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
CREATE INDEX referral_outbox_events_status_idx ON referral_outbox_events (status);
CREATE INDEX referral_outbox_events_agg_idx ON referral_outbox_events (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX referral_outbox_events_pending_idx ON referral_outbox_events (seq) WHERE status = 'pending';

CREATE TABLE share_links (
    short_code     TEXT PRIMARY KEY,
    target_type    TEXT        NOT NULL,
    target_id      TEXT        NOT NULL,
    utm            JSONB       NOT NULL DEFAULT '{}'::jsonb,
    og_title       TEXT        NOT NULL DEFAULT '',
    og_description TEXT        NOT NULL DEFAULT '',
    og_image_url   TEXT        NOT NULL DEFAULT '',
    click_count    BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by     TEXT        NOT NULL DEFAULT '',
    dedupe_key     TEXT UNIQUE,
    last_used_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT share_links_target_type_check
        CHECK (target_type IN ('listing', 'shop', 'seller', 'referral'))
);
CREATE INDEX idx_share_links_target ON share_links (target_type, target_id);
CREATE INDEX idx_share_links_creator ON share_links (created_by, created_at DESC) WHERE created_by <> '';
CREATE INDEX idx_share_links_unowned ON share_links (last_used_at) WHERE created_by = '' AND target_type <> 'referral';
