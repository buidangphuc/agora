CREATE TABLE favorites (
    user_id    TEXT        NOT NULL,
    listing_id TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, listing_id)
);
CREATE INDEX favorites_user_idx ON favorites (user_id);

CREATE TABLE listing_stats (
    listing_id     TEXT   PRIMARY KEY,
    view_count     BIGINT NOT NULL DEFAULT 0,
    favorite_count BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE reviews (
    id                VARCHAR(64)  PRIMARY KEY,
    listing_id        VARCHAR(64)  NOT NULL,
    user_id           VARCHAR(64)  NOT NULL,
    user_name         VARCHAR(128) NOT NULL DEFAULT '',
    order_id          VARCHAR(64)  NOT NULL DEFAULT '',
    rating            INT          NOT NULL,
    comment           TEXT         NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    media_urls        TEXT[]       NOT NULL DEFAULT '{}',
    helpful_count     BIGINT       NOT NULL DEFAULT 0,
    verified_purchase BOOLEAN      NOT NULL DEFAULT FALSE,
    seller_id         VARCHAR(64)  NOT NULL DEFAULT '',
    hidden_at         TIMESTAMPTZ,
    hidden_by         VARCHAR(64)  NOT NULL DEFAULT '',
    hide_reason       TEXT         NOT NULL DEFAULT '',
    CONSTRAINT reviews_rating_check CHECK (rating >= 1 AND rating <= 5)
);
CREATE INDEX idx_reviews_listing_id ON reviews (listing_id, created_at DESC);
CREATE INDEX idx_reviews_seller_id ON reviews (seller_id, created_at DESC);
CREATE INDEX idx_reviews_user_id ON reviews (user_id);
CREATE UNIQUE INDEX uq_reviews_order_listing_verified ON reviews (order_id, listing_id)
    WHERE verified_purchase;

CREATE TABLE product_questions (
    id            VARCHAR(64) PRIMARY KEY,
    listing_id    VARCHAR(64) NOT NULL,
    user_id       VARCHAR(64) NOT NULL,
    question_text TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_product_questions_listing_id ON product_questions (listing_id, created_at DESC);
CREATE INDEX idx_product_questions_user_id ON product_questions (user_id);

CREATE TABLE product_answers (
    id            VARCHAR(64) PRIMARY KEY,
    question_id   VARCHAR(64) NOT NULL REFERENCES product_questions (id) ON DELETE CASCADE,
    listing_id    VARCHAR(64) NOT NULL DEFAULT '',
    user_id       VARCHAR(64) NOT NULL,
    answer_text   TEXT        NOT NULL,
    is_shop_reply BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_product_answers_question_id ON product_answers (question_id, created_at);
CREATE INDEX idx_product_answers_user_id ON product_answers (user_id);

CREATE TABLE disputes (
    id            VARCHAR(64) PRIMARY KEY,
    order_id      VARCHAR(64) NOT NULL,
    claimant_id   VARCHAR(64) NOT NULL,
    defendant_id  VARCHAR(64) NOT NULL,
    reason        TEXT        NOT NULL,
    evidence_urls TEXT[]      NOT NULL DEFAULT '{}',
    status        VARCHAR(32) NOT NULL DEFAULT 'OPEN',
    resolution    TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    return_id     VARCHAR(64) NOT NULL DEFAULT '',
    ruling        INT         NOT NULL DEFAULT 0,
    CONSTRAINT disputes_status_check CHECK (status IN ('OPEN', 'INVESTIGATING', 'RESOLVED', 'REJECTED'))
);
CREATE INDEX idx_disputes_claimant_id ON disputes (claimant_id);
CREATE INDEX idx_disputes_defendant_id ON disputes (defendant_id);
CREATE INDEX idx_disputes_order_id ON disputes (order_id);
CREATE INDEX idx_disputes_status ON disputes (status);
CREATE INDEX idx_disputes_status_created ON disputes (status, created_at, id);
CREATE UNIQUE INDEX uq_disputes_open_return ON disputes (return_id)
    WHERE return_id <> '' AND status IN ('OPEN', 'INVESTIGATING');

CREATE TABLE collections (
    id         VARCHAR(64)  PRIMARY KEY,
    user_id    VARCHAR(64)  NOT NULL,
    name       VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_collections_user_id ON collections (user_id, created_at DESC);

CREATE TABLE collection_items (
    collection_id VARCHAR(64) NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    listing_id    VARCHAR(64) NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (collection_id, listing_id)
);
CREATE INDEX idx_collection_items_collection ON collection_items (collection_id, created_at DESC);

CREATE TABLE review_helpful_votes (
    review_id  VARCHAR(64) NOT NULL REFERENCES reviews (id) ON DELETE CASCADE,
    user_id    VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (review_id, user_id)
);

CREATE TABLE review_replies (
    review_id  VARCHAR(64) PRIMARY KEY REFERENCES reviews (id) ON DELETE CASCADE,
    seller_id  VARCHAR(64) NOT NULL,
    body       TEXT        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_review_replies_seller_id ON review_replies (seller_id);

CREATE TABLE view_history (
    user_id    TEXT        NOT NULL,
    listing_id TEXT        NOT NULL,
    viewed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, listing_id)
);
CREATE INDEX view_history_user_recent_idx ON view_history (user_id, viewed_at DESC);

CREATE TABLE follows (
    user_id    TEXT        NOT NULL,
    seller_id  TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, seller_id)
);
CREATE INDEX follows_seller_idx ON follows (seller_id);
CREATE INDEX follows_user_idx ON follows (user_id);

CREATE TABLE seller_listings (
    seller_id  TEXT        NOT NULL,
    listing_id TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (seller_id, listing_id)
);
CREATE INDEX seller_listings_listing_idx ON seller_listings (listing_id);
CREATE INDEX seller_listings_recent_idx ON seller_listings (seller_id, created_at DESC, listing_id DESC);
CREATE INDEX seller_listings_seller_idx ON seller_listings (seller_id, listing_id);

CREATE TABLE seller_listing_events (
    listing_id    TEXT        PRIMARY KEY,
    last_event_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE outbox (
    seq            BIGSERIAL   PRIMARY KEY,
    event_id       UUID        NOT NULL UNIQUE,
    type           TEXT        NOT NULL,
    key            TEXT        NOT NULL,
    payload        BYTEA       NOT NULL,
    principal_id   TEXT        NOT NULL DEFAULT '',
    principal_type TEXT        NOT NULL DEFAULT '',
    request_id     TEXT        NOT NULL DEFAULT '',
    occurred_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at   TIMESTAMPTZ
);
CREATE INDEX outbox_published_idx ON outbox (published_at)
    WHERE published_at IS NOT NULL;
CREATE INDEX outbox_unpublished_idx ON outbox (seq)
    WHERE published_at IS NULL;

CREATE TABLE reports (
    id              VARCHAR(64) PRIMARY KEY,
    target_type     VARCHAR(32) NOT NULL,
    target_id       VARCHAR(64) NOT NULL,
    reason_code     VARCHAR(32) NOT NULL,
    note            TEXT        NOT NULL DEFAULT '',
    reporter_id     VARCHAR(64) NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at     TIMESTAMPTZ,
    resolved_by     VARCHAR(64) NOT NULL DEFAULT '',
    resolution_note TEXT        NOT NULL DEFAULT '',
    CONSTRAINT reports_reason_code_check CHECK (
        reason_code IN ('prohibited_item', 'counterfeit', 'scam', 'misleading', 'inappropriate', 'other')
    )
);
CREATE INDEX idx_reports_resolved_at ON reports (resolved_at);
CREATE INDEX idx_reports_status_created ON reports (status, created_at, id);
CREATE INDEX idx_reports_target ON reports (target_id);
CREATE UNIQUE INDEX uq_reports_open_reporter_target ON reports (reporter_id, target_type, target_id)
    WHERE status = 'OPEN';

CREATE TABLE engagement_outbox_events (
    event_id       TEXT        PRIMARY KEY,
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
    available_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX engagement_outbox_events_agg_idx ON engagement_outbox_events (aggregate_type, aggregate_id, seq)
    WHERE status <> 'published';
CREATE INDEX engagement_outbox_events_pending_idx ON engagement_outbox_events (seq)
    WHERE status = 'pending';
CREATE INDEX engagement_outbox_events_status_idx ON engagement_outbox_events (status);
