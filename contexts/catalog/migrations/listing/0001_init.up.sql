CREATE TABLE listings (
    id                     TEXT        PRIMARY KEY,
    title                  TEXT        NOT NULL,
    description            TEXT        NOT NULL DEFAULT '',
    price                  BIGINT      NOT NULL,
    currency               TEXT        NOT NULL,
    status                 TEXT        NOT NULL DEFAULT 'draft',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    seller_id              TEXT        NOT NULL DEFAULT '',
    image_keys             TEXT[]      NOT NULL DEFAULT '{}',
    category_id            TEXT        NOT NULL DEFAULT '',
    stock                  INT         NOT NULL DEFAULT 0,
    moderation_reason_code TEXT        NOT NULL DEFAULT '',
    moderation_note        TEXT        NOT NULL DEFAULT '',
    screen_flags           TEXT[]      NOT NULL DEFAULT '{}',
    moderation_decided_at  TIMESTAMPTZ,
    submitted_at           TIMESTAMPTZ,
    held_prior_status      TEXT
);
CREATE INDEX listings_category_idx ON listings (category_id);
CREATE INDEX listings_moderation_queue_idx ON listings (submitted_at, id)
    WHERE status = 'pending_review';
CREATE INDEX listings_owner_status_idx ON listings (seller_id, status, id);
CREATE INDEX listings_seller_hold_idx ON listings (seller_id)
    WHERE status IN ('published', 'pending_review', 'held');
CREATE INDEX listings_seller_idx ON listings (seller_id);
CREATE INDEX listings_status_idx ON listings (status);
CREATE INDEX listings_status_newest_idx ON listings (status, created_at DESC, id DESC);
ALTER TABLE listings
    ADD CONSTRAINT listings_stock_nonneg CHECK (stock >= 0) NOT VALID;

CREATE TABLE categories (
    id            TEXT        PRIMARY KEY,
    name          TEXT        NOT NULL,
    slug          TEXT        NOT NULL UNIQUE,
    parent_id     TEXT        REFERENCES categories (id) ON DELETE SET NULL,
    display_order INT         NOT NULL DEFAULT 0,
    icon_url      TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX categories_order_idx ON categories (display_order);
CREATE INDEX categories_parent_idx ON categories (parent_id);

CREATE TABLE listing_variants (
    id         TEXT        PRIMARY KEY,
    listing_id TEXT        NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    name       TEXT        NOT NULL,
    sku        TEXT        NOT NULL DEFAULT '',
    price      BIGINT      NOT NULL DEFAULT 0,
    stock      INT         NOT NULL DEFAULT 0,
    image_url  TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    options    JSONB       NOT NULL DEFAULT '[]',
    CONSTRAINT listing_variants_options_array CHECK (jsonb_typeof(options) = 'array')
);
CREATE INDEX listing_variants_listing_idx ON listing_variants (listing_id);
ALTER TABLE listing_variants
    ADD CONSTRAINT listing_variants_stock_nonneg CHECK (stock >= 0) NOT VALID;

CREATE TABLE offer_update_results (
    seller_id       TEXT        NOT NULL,
    idempotency_key TEXT        NOT NULL,
    listing_id      TEXT        NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    request_hash    BYTEA       NOT NULL,
    results         JSONB       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (seller_id, idempotency_key, listing_id)
);
CREATE INDEX offer_update_results_listing_idx ON offer_update_results (listing_id);
CREATE INDEX offer_update_results_created_idx ON offer_update_results (created_at);

CREATE TABLE outbox_events (
    event_id       TEXT        PRIMARY KEY,
    aggregate_type TEXT        NOT NULL,
    aggregate_id   TEXT        NOT NULL,
    event_type     TEXT        NOT NULL,
    payload        BYTEA       NOT NULL,
    principal      BYTEA,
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
CREATE INDEX outbox_events_agg_idx ON outbox_events (aggregate_type, aggregate_id, seq)
    WHERE status <> 'published';
CREATE INDEX outbox_events_pending_idx ON outbox_events (seq)
    WHERE status = 'pending';
CREATE INDEX outbox_events_status_idx ON outbox_events (status);

CREATE TABLE reservations (
    reservation_id TEXT        PRIMARY KEY,
    listing_id     TEXT        NOT NULL,
    variant_id     TEXT        NOT NULL DEFAULT '',
    quantity       INT         NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'active',
    expires_at     TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_at    TIMESTAMPTZ
);
CREATE INDEX reservations_sweep_idx ON reservations (expires_at)
    WHERE status = 'active';
ALTER TABLE reservations
    ADD CONSTRAINT reservations_status_check CHECK (status IN ('active', 'committed', 'released')) NOT VALID;
COMMENT ON COLUMN reservations.status IS 'active | committed | released (active -> committed | released; committed -> released)';

CREATE TABLE storefronts (
    seller_id  TEXT        PRIMARY KEY,
    slug       TEXT        NOT NULL,
    config     JSONB       NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX storefronts_slug_key ON storefronts (slug);

CREATE TABLE bundles (
    id           TEXT        PRIMARY KEY,
    seller_id    TEXT        NOT NULL,
    title        TEXT        NOT NULL,
    listing_ids  TEXT[]      NOT NULL DEFAULT '{}',
    bundle_price BIGINT      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX bundles_seller_id_idx ON bundles (seller_id, id);

CREATE TABLE processed_events (
    event_id     TEXT        PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE seller_status_applied (
    user_id    TEXT        PRIMARY KEY,
    changed_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE erased_sellers (
    user_hash TEXT        PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO categories (id, name, slug, parent_id, display_order, icon_url) VALUES
    ('cat-electronics', 'Điện tử & Công nghệ', 'dien-tu-cong-nghe', NULL, 1, '📱'),
    ('cat-fashion', 'Thời trang & Phụ kiện', 'thoi-trang-phu-kien', NULL, 2, '👕'),
    ('cat-home', 'Nhà cửa & Đời sống', 'nha-cua-doi-song', NULL, 3, '🏠'),
    ('cat-beauty', 'Sắc đẹp & Sức khỏe', 'sac-dep-suc-khoe', NULL, 4, '💄'),
    ('cat-sports', 'Thể thao & Du lịch', 'the-thao-du-lich', NULL, 5, '⚽'),
    ('cat-books', 'Sách & Văn phòng phẩm', 'sach-van-phong-pham', NULL, 6, '📚'),
    ('cat-food', 'Bách hóa & Thực phẩm', 'bach-hoa-thuc-pham', NULL, 7, '🍎'),
    ('cat-appliances', 'Thiết bị gia dụng', 'thiet-bi-gia-dung', NULL, 8, '🔌');
