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
    archived_at    TIMESTAMPTZ,
    CONSTRAINT vouchers_code_unique UNIQUE (code),
    CONSTRAINT vouchers_code_upper_check CHECK (code = upper(btrim(code))),
    CONSTRAINT vouchers_new_user_owner_check CHECK (kind <> 2 OR owner_user_id <> '')
);

CREATE INDEX vouchers_seller_idx ON vouchers (seller_id);
CREATE INDEX vouchers_owner_idx ON vouchers (owner_user_id) WHERE owner_user_id <> '';
CREATE UNIQUE INDEX vouchers_new_user_owner_unique ON vouchers (owner_user_id) WHERE kind = 2;

CREATE TABLE voucher_reservations (
    id              TEXT PRIMARY KEY,
    reservation_id  TEXT NOT NULL,
    voucher_id      TEXT NOT NULL REFERENCES vouchers (id) ON DELETE RESTRICT,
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

CREATE TABLE voucher_saves (
    user_id    TEXT NOT NULL,
    voucher_id TEXT NOT NULL REFERENCES vouchers (id) ON DELETE CASCADE,
    saved_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, voucher_id)
);

CREATE INDEX voucher_saves_voucher_idx ON voucher_saves (voucher_id);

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
    id              TEXT PRIMARY KEY,
    listing_id      TEXT NOT NULL,
    variant_id      TEXT NOT NULL DEFAULT '',
    sale_price      BIGINT NOT NULL,
    stock_cap       BIGINT NOT NULL DEFAULT 0,
    stock_sold      BIGINT NOT NULL DEFAULT 0,
    starts_at       TIMESTAMPTZ,
    ends_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at    TIMESTAMPTZ,
    seller_id       TEXT NOT NULL DEFAULT '',
    per_buyer_limit BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT flash_sale_campaigns_per_buyer_limit_check CHECK (per_buyer_limit >= 0)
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
    buyer_id       TEXT NOT NULL DEFAULT '',
    CONSTRAINT flash_sale_holds_reservation_unique PRIMARY KEY (reservation_id),
    CONSTRAINT flash_sale_holds_quantity_check CHECK (quantity > 0)
);

CREATE INDEX flash_sale_holds_campaign_idx ON flash_sale_holds (campaign_id, status);
CREATE INDEX flash_sale_holds_buyer_idx ON flash_sale_holds (campaign_id, buyer_id) WHERE buyer_id <> '';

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
    limits     JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    term_days  INT NOT NULL DEFAULT 30,
    CONSTRAINT subscription_plans_term_days_positive CHECK (term_days > 0),
    CONSTRAINT subscription_plans_limits_check CHECK ((
        limits->>'analytics' IN ('basic', 'advanced')
        AND jsonb_typeof(limits->'priority_support') = 'boolean'
        AND jsonb_typeof(limits->'max_listings'->'unlimited') = 'boolean'
        AND jsonb_typeof(limits->'max_listings'->'count') = 'number'
        AND limits->'max_listings'->'count' >= '0'::jsonb
        AND jsonb_typeof(limits->'featured_listings'->'unlimited') = 'boolean'
        AND jsonb_typeof(limits->'featured_listings'->'count') = 'number'
        AND limits->'featured_listings'->'count' >= '0'::jsonb
    ) IS TRUE)
);

INSERT INTO subscription_plans (id, tier, price, features, limits) VALUES
    ('plan_free', 1, 0,
     ARRAY['Đăng tối đa 10 tin', 'Thống kê cơ bản'],
     '{"max_listings": {"unlimited": false, "count": 10}, "featured_listings": {"unlimited": false, "count": 0}, "analytics": "basic", "priority_support": false}'),
    ('plan_pro', 2, 199000,
     ARRAY['Đăng tối đa 100 tin', '5 tin nổi bật mỗi tháng', 'Thống kê nâng cao'],
     '{"max_listings": {"unlimited": false, "count": 100}, "featured_listings": {"unlimited": false, "count": 5}, "analytics": "advanced", "priority_support": false}'),
    ('plan_premium', 3, 499000,
     ARRAY['Đăng tin không giới hạn', '50 tin nổi bật mỗi tháng', 'Thống kê nâng cao', 'Hỗ trợ ưu tiên'],
     '{"max_listings": {"unlimited": true, "count": 0}, "featured_listings": {"unlimited": false, "count": 50}, "analytics": "advanced", "priority_support": true}');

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
    id              TEXT PRIMARY KEY,
    seller_id       TEXT NOT NULL DEFAULT '',
    listing_id      TEXT NOT NULL,
    budget          BIGINT NOT NULL DEFAULT 0,
    bid             BIGINT NOT NULL DEFAULT 0,
    status          INT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    spent           BIGINT NOT NULL DEFAULT 0,
    impressions     BIGINT NOT NULL DEFAULT 0,
    clicks          BIGINT NOT NULL DEFAULT 0,
    category_id     TEXT NOT NULL DEFAULT '',
    unbilled_clicks BIGINT NOT NULL DEFAULT 0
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

CREATE TABLE ad_click_days (
    campaign_id VARCHAR(64) NOT NULL,
    day         DATE NOT NULL,
    clicker_key TEXT NOT NULL,
    PRIMARY KEY (campaign_id, day, clicker_key)
);

CREATE INDEX ad_click_days_day_idx ON ad_click_days (day);

CREATE TABLE xu_accounts (
    user_id      TEXT PRIMARY KEY,
    streak       INT NOT NULL DEFAULT 0,
    last_checkin DATE,
    CONSTRAINT xu_accounts_streak_check CHECK (streak >= 0)
);

CREATE TABLE xu_lots (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES xu_accounts (user_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    source_id  TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    remaining  BIGINT NOT NULL,
    earned_at  TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_lots_source_unique UNIQUE (kind, source_id),
    CONSTRAINT xu_lots_kind_check CHECK (kind IN ('CHECK_IN', 'REFERRAL', 'RETURN')),
    CONSTRAINT xu_lots_amount_check CHECK (amount > 0),
    CONSTRAINT xu_lots_remaining_check CHECK (remaining >= 0 AND remaining <= amount)
);

CREATE INDEX xu_lots_user_idx ON xu_lots (user_id, expires_at, id);
CREATE INDEX xu_lots_open_idx ON xu_lots (expires_at) WHERE remaining > 0;
CREATE INDEX xu_lots_earned_idx ON xu_lots (earned_at);

CREATE TABLE xu_entries (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES xu_accounts (user_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    ref        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_entries_ref_unique UNIQUE (kind, ref),
    CONSTRAINT xu_entries_kind_check CHECK (kind IN ('CHECK_IN', 'REFERRAL', 'SPEND', 'RETURN', 'EXPIRE')),
    CONSTRAINT xu_entries_amount_check CHECK (amount <> 0)
);

CREATE INDEX xu_entries_user_idx ON xu_entries (user_id, created_at DESC, id DESC);
CREATE INDEX xu_entries_created_idx ON xu_entries (created_at);

CREATE TABLE xu_holds (
    order_id    TEXT PRIMARY KEY,
    checkout_id TEXT NOT NULL,
    user_id     TEXT NOT NULL,
    amount      BIGINT NOT NULL,
    returned    BIGINT NOT NULL DEFAULT 0,
    state       TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_holds_amount_check CHECK (amount > 0),
    CONSTRAINT xu_holds_returned_check CHECK (returned >= 0 AND returned <= amount),
    CONSTRAINT xu_holds_state_check CHECK (state IN ('HELD', 'BOUND', 'CLOSED'))
);

CREATE INDEX xu_holds_checkout_idx ON xu_holds (checkout_id);
CREATE INDEX xu_holds_user_idx ON xu_holds (user_id) WHERE user_id <> '';
CREATE INDEX xu_holds_held_idx ON xu_holds (expires_at) WHERE state = 'HELD';

CREATE TABLE xu_hold_lots (
    order_id TEXT NOT NULL REFERENCES xu_holds (order_id) ON DELETE CASCADE,
    lot_id   TEXT NOT NULL REFERENCES xu_lots (id) ON DELETE CASCADE,
    amount   BIGINT NOT NULL,
    returned BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (order_id, lot_id),
    CONSTRAINT xu_hold_lots_amount_check CHECK (amount > 0),
    CONSTRAINT xu_hold_lots_returned_check CHECK (returned >= 0 AND returned <= amount)
);

CREATE INDEX xu_hold_lots_lot_idx ON xu_hold_lots (lot_id);

CREATE TABLE xu_returns (
    order_id   TEXT NOT NULL REFERENCES xu_holds (order_id) ON DELETE CASCADE,
    refund_key TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    returned   BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (order_id, refund_key),
    CONSTRAINT xu_returns_amount_check CHECK (amount > 0 AND returned >= 0 AND returned <= amount)
);

CREATE TABLE promotion_processed_events (
    event_id     TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX promotion_processed_events_at_idx ON promotion_processed_events (processed_at);

CREATE TABLE promotion_erased_users (
    user_hmac TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL
);
