CREATE TABLE vouchers (
    id             TEXT PRIMARY KEY,
    code           TEXT NOT NULL,
    scope          INT NOT NULL DEFAULT 0,
    seller_id      TEXT NOT NULL DEFAULT '',
    discount_type  INT NOT NULL DEFAULT 0,
    discount_value BIGINT NOT NULL DEFAULT 0,
    min_spend      BIGINT NOT NULL DEFAULT 0,
    max_discount   BIGINT NOT NULL DEFAULT 0,
    quota          BIGINT NOT NULL DEFAULT 0,
    used           BIGINT NOT NULL DEFAULT 0,
    starts_at      TIMESTAMPTZ,
    ends_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    active         BOOLEAN NOT NULL DEFAULT true,
    deactivated_at TIMESTAMPTZ,
    owner_user_id  TEXT NOT NULL DEFAULT '',
    kind           INT NOT NULL DEFAULT 1,
    per_user_limit INT NOT NULL DEFAULT 0,
    new_user_only  BOOLEAN NOT NULL DEFAULT false,
    CONSTRAINT vouchers_code_unique UNIQUE (code),
    CONSTRAINT vouchers_new_user_owner_check CHECK (kind <> 2 OR owner_user_id <> '')
);

CREATE INDEX vouchers_seller_idx ON vouchers (seller_id);
CREATE INDEX vouchers_owner_idx ON vouchers (owner_user_id) WHERE owner_user_id <> '';
CREATE UNIQUE INDEX vouchers_new_user_owner_unique ON vouchers (owner_user_id) WHERE kind = 2;

CREATE TABLE voucher_reservations (
    id              TEXT PRIMARY KEY,
    reservation_id  TEXT NOT NULL,
    voucher_id      TEXT NOT NULL REFERENCES vouchers (id) ON DELETE CASCADE,
    buyer_id        TEXT NOT NULL,
    discount_amount BIGINT NOT NULL DEFAULT 0,
    status          TEXT NOT NULL DEFAULT 'reserved',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL,
    order_id        TEXT NOT NULL DEFAULT '',
    bound_at        TIMESTAMPTZ,
    CONSTRAINT voucher_reservations_reservation_unique UNIQUE (reservation_id)
);

CREATE INDEX voucher_reservations_voucher_idx ON voucher_reservations (voucher_id);
CREATE INDEX voucher_reservations_buyer_idx ON voucher_reservations (voucher_id, buyer_id);
CREATE INDEX voucher_reservations_live_idx ON voucher_reservations (voucher_id) WHERE status = 'reserved';

CREATE TABLE new_user_voucher_state (
    user_id       TEXT PRIMARY KEY,
    registered    BOOLEAN NOT NULL DEFAULT false,
    has_code      BOOLEAN NOT NULL DEFAULT false,
    verdict       TEXT NOT NULL DEFAULT '',
    registered_at TIMESTAMPTZ,
    issued_at     TIMESTAMPTZ,
    updated_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX new_user_voucher_state_pending_idx ON new_user_voucher_state (registered_at)
    WHERE issued_at IS NULL AND registered AND has_code AND verdict = '';
CREATE INDEX new_user_voucher_state_issued_idx ON new_user_voucher_state (issued_at) WHERE issued_at IS NOT NULL;

CREATE TABLE flash_sale_campaigns (
    id           TEXT PRIMARY KEY,
    listing_id   TEXT NOT NULL,
    variant_id   TEXT NOT NULL DEFAULT '',
    sale_price   BIGINT NOT NULL,
    stock_cap    BIGINT NOT NULL DEFAULT 0,
    stock_sold   BIGINT NOT NULL DEFAULT 0,
    starts_at    TIMESTAMPTZ,
    ends_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ,
    seller_id    TEXT NOT NULL DEFAULT ''
);

CREATE INDEX flash_sale_campaigns_listing_idx ON flash_sale_campaigns (listing_id);
CREATE INDEX flash_sale_campaigns_seller_idx ON flash_sale_campaigns (seller_id) WHERE seller_id <> '';

CREATE TABLE flash_sale_holds (
    reservation_id TEXT NOT NULL,
    campaign_id    TEXT NOT NULL REFERENCES flash_sale_campaigns (id),
    listing_id     TEXT NOT NULL,
    variant_id     TEXT NOT NULL DEFAULT '',
    quantity       BIGINT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'reserved',
    expires_at     TIMESTAMPTZ NOT NULL,
    released_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT flash_sale_holds_reservation_unique PRIMARY KEY (reservation_id),
    CONSTRAINT flash_sale_holds_quantity_check CHECK (quantity > 0)
);

CREATE INDEX flash_sale_holds_campaign_idx ON flash_sale_holds (campaign_id, status);

CREATE TABLE campaign_idempotency (
    actor_id     TEXT NOT NULL,
    key          TEXT NOT NULL,
    payload_hash TEXT NOT NULL,
    campaign_id  TEXT NOT NULL REFERENCES flash_sale_campaigns (id),
    created_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (actor_id, key)
);

CREATE INDEX campaign_idempotency_created_idx ON campaign_idempotency (created_at);

CREATE TABLE subscription_plans (
    id         TEXT PRIMARY KEY,
    tier       INT NOT NULL,
    price      BIGINT NOT NULL DEFAULT 0,
    features   TEXT[] NOT NULL DEFAULT '{}',
    limits     JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    term_days  INT NOT NULL DEFAULT 30,
    CONSTRAINT subscription_plans_term_days_positive CHECK (term_days > 0)
);

INSERT INTO subscription_plans (id, tier, price, features, limits) VALUES
    ('plan_free', 1, 0,
     ARRAY['Đăng tối đa 10 tin', 'Thống kê cơ bản'],
     '{"max_listings":"10","featured_listings":"0","analytics":"basic","priority_support":"false"}'),
    ('plan_pro', 2, 199000,
     ARRAY['Đăng tối đa 100 tin', '5 tin nổi bật mỗi tháng', 'Thống kê nâng cao'],
     '{"max_listings":"100","featured_listings":"5","analytics":"advanced","priority_support":"false"}'),
    ('plan_premium', 3, 499000,
     ARRAY['Đăng tin không giới hạn', '50 tin nổi bật mỗi tháng', 'Thống kê nâng cao', 'Hỗ trợ ưu tiên'],
     '{"max_listings":"-1","featured_listings":"50","analytics":"advanced","priority_support":"true"}');

CREATE TABLE seller_subscriptions (
    id                   TEXT PRIMARY KEY,
    seller_id            TEXT NOT NULL,
    plan_id              TEXT NOT NULL REFERENCES subscription_plans (id),
    status               TEXT NOT NULL DEFAULT 'active',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    current_period_start TIMESTAMPTZ,
    current_period_end   TIMESTAMPTZ,
    auto_renew           BOOLEAN NOT NULL DEFAULT false,
    pending_plan_id      TEXT,
    period_seq           BIGINT NOT NULL DEFAULT 0,
    attempt_plan_id      TEXT,
    attempt_period_seq   BIGINT,
    attempt_amount       BIGINT,
    CONSTRAINT seller_subscriptions_seller_unique UNIQUE (seller_id)
);

CREATE INDEX seller_subscriptions_seller_idx ON seller_subscriptions (seller_id);
CREATE INDEX seller_subscriptions_due_idx ON seller_subscriptions (current_period_end) WHERE status = 'active';

CREATE TABLE ad_campaigns (
    id          TEXT PRIMARY KEY,
    seller_id   TEXT NOT NULL DEFAULT '',
    listing_id  TEXT NOT NULL,
    budget      BIGINT NOT NULL DEFAULT 0,
    bid         BIGINT NOT NULL DEFAULT 0,
    status      INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    spent       BIGINT NOT NULL DEFAULT 0,
    impressions BIGINT NOT NULL DEFAULT 0,
    clicks      BIGINT NOT NULL DEFAULT 0,
    category_id TEXT NOT NULL DEFAULT ''
);

CREATE INDEX ad_campaigns_seller_idx ON ad_campaigns (seller_id);
CREATE INDEX ad_campaigns_status_bid_idx ON ad_campaigns (status, bid DESC);
CREATE INDEX ad_campaigns_serving_idx ON ad_campaigns (status, bid DESC, created_at);

CREATE TABLE ad_impressions (
    token       TEXT PRIMARY KEY,
    campaign_id TEXT NOT NULL REFERENCES ad_campaigns (id),
    listing_id  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    clicked_at  TIMESTAMPTZ
);

CREATE INDEX ad_impressions_campaign_idx ON ad_impressions (campaign_id);

CREATE TABLE promotion_processed_events (
    event_id     TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX promotion_processed_events_at_idx ON promotion_processed_events (processed_at);

CREATE TABLE promotion_outbox (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload        BYTEA NOT NULL,
    topic          TEXT,
    request_id     TEXT NOT NULL DEFAULT '',
    traceparent    TEXT,
    seq            BIGSERIAL,
    status         TEXT NOT NULL DEFAULT 'pending',
    attempts       INT NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX promotion_outbox_status_idx ON promotion_outbox (status);
CREATE INDEX promotion_outbox_agg_idx ON promotion_outbox (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX promotion_outbox_pending_idx ON promotion_outbox (seq) WHERE status = 'pending';
