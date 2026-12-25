CREATE TABLE cart_items (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL,
    listing_id      TEXT NOT NULL,
    variant_id      TEXT NOT NULL DEFAULT '',
    quantity        INT NOT NULL DEFAULT 1,
    unit_price      BIGINT NOT NULL,
    title           TEXT NOT NULL,
    variant_name    TEXT NOT NULL DEFAULT '',
    image_url       TEXT NOT NULL DEFAULT '',
    seller_id       TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    bundle_id       TEXT NOT NULL DEFAULT '',
    bundle_discount BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX cart_items_user_idx ON cart_items (user_id);
CREATE UNIQUE INDEX cart_items_unique_user_item_bundle ON cart_items (user_id, listing_id, variant_id, bundle_id);

CREATE TABLE orders (
    id                       TEXT PRIMARY KEY,
    buyer_id                 TEXT NOT NULL,
    seller_id                TEXT NOT NULL,
    status                   INT NOT NULL DEFAULT 1,
    total_amount             BIGINT NOT NULL,
    currency                 TEXT NOT NULL DEFAULT 'VND',
    shipping_address         JSONB NOT NULL DEFAULT '{}'::jsonb,
    tracking_number          TEXT NOT NULL DEFAULT '',
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    shipping_fee             BIGINT NOT NULL DEFAULT 0,
    items_subtotal           BIGINT NOT NULL DEFAULT 0,
    payment_method           INT NOT NULL DEFAULT 1,
    voucher_code             TEXT NOT NULL DEFAULT '',
    discount_amount          BIGINT NOT NULL DEFAULT 0,
    paid_at                  TIMESTAMPTZ,
    payment_due_at           TIMESTAMPTZ,
    payment_reminder_sent_at TIMESTAMPTZ,
    cancel_reason            INT NOT NULL DEFAULT 0,
    shipped_at               TIMESTAMPTZ,
    auto_complete_at         TIMESTAMPTZ,
    completed_at             TIMESTAMPTZ,
    return_window_ends_at    TIMESTAMPTZ,
    ship_by                  TIMESTAMPTZ,
    checkout_id              TEXT NOT NULL DEFAULT '',
    platform_voucher_code    TEXT NOT NULL DEFAULT '',
    platform_discount_amount BIGINT NOT NULL DEFAULT 0,
    voucher_settle_state     SMALLINT NOT NULL DEFAULT 0,
    flash_release_owed       BOOLEAN NOT NULL DEFAULT false,
    flash_held               BOOLEAN,
    ship_reminder_sent_at    TIMESTAMPTZ,
    xu_amount                BIGINT NOT NULL DEFAULT 0,
    xu_release_owed          BOOLEAN NOT NULL DEFAULT false,
    direct_refunded_amount   BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT orders_xu_amount_check CHECK (xu_amount >= 0),
    CONSTRAINT orders_direct_refunded_amount_check CHECK (direct_refunded_amount >= 0)
);

ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status BETWEEN 1 AND 5) NOT VALID;

CREATE INDEX orders_buyer_idx ON orders (buyer_id);
CREATE INDEX orders_seller_idx ON orders (seller_id);
CREATE INDEX orders_seller_status_created_idx ON orders (seller_id, status, created_at DESC, id DESC);
CREATE INDEX orders_checkout_id_idx ON orders (checkout_id) WHERE checkout_id <> '';
CREATE INDEX orders_payment_due_at_pending_idx ON orders (payment_due_at) WHERE status = 1 AND payment_due_at IS NOT NULL;
CREATE INDEX orders_auto_complete_at_shipped_idx ON orders (auto_complete_at) WHERE status = 3 AND auto_complete_at IS NOT NULL;
CREATE INDEX orders_voucher_unsettled_idx ON orders (updated_at, id) WHERE voucher_settle_state <> 0;
CREATE INDEX orders_flash_release_owed_idx ON orders (updated_at, id) WHERE flash_release_owed;
CREATE INDEX orders_xu_release_owed_idx ON orders (updated_at, id) WHERE xu_release_owed;
CREATE INDEX orders_ship_by_unreminded_idx ON orders (ship_by) WHERE status IN (1, 2) AND ship_by IS NOT NULL AND ship_reminder_sent_at IS NULL;
CREATE INDEX orders_updated_at_idx ON orders (updated_at, id);

CREATE TABLE order_items (
    id              TEXT PRIMARY KEY,
    order_id        TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    listing_id      TEXT NOT NULL,
    variant_id      TEXT NOT NULL DEFAULT '',
    title           TEXT NOT NULL,
    variant_name    TEXT NOT NULL DEFAULT '',
    quantity        INT NOT NULL,
    unit_price      BIGINT NOT NULL,
    image_url       TEXT NOT NULL DEFAULT '',
    bundle_id       TEXT NOT NULL DEFAULT '',
    bundle_discount BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX order_items_order_idx ON order_items (order_id);

CREATE TABLE order_returns (
    id                TEXT PRIMARY KEY,
    order_id          TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    buyer_id          TEXT NOT NULL,
    seller_id         TEXT NOT NULL,
    reason            TEXT NOT NULL,
    refund_amount     BIGINT NOT NULL,
    status            INT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    auto_approve_at   TIMESTAMPTZ,
    auto_refund_at    TIMESTAMPTZ,
    status_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cash_part         BIGINT NOT NULL DEFAULT 0,
    xu_part           BIGINT NOT NULL DEFAULT 0,
    voucher_part      BIGINT NOT NULL DEFAULT 0,
    valued_at         TIMESTAMPTZ,
    xu_return_owed    BOOLEAN NOT NULL DEFAULT false,
    CONSTRAINT order_returns_parts_check CHECK (
        cash_part >= 0 AND xu_part >= 0 AND voucher_part >= 0
        AND (valued_at IS NULL OR cash_part + xu_part = refund_amount)
    ),
    CONSTRAINT order_returns_valued_status_check CHECK (valued_at IS NULL OR status IN (2, 5))
);

CREATE INDEX order_returns_order_idx ON order_returns (order_id);
CREATE INDEX order_returns_buyer_idx ON order_returns (buyer_id);
CREATE INDEX order_returns_seller_idx ON order_returns (seller_id);
CREATE INDEX order_returns_auto_approve_at_pending_idx ON order_returns (auto_approve_at) WHERE status = 1 AND auto_approve_at IS NOT NULL;
CREATE INDEX order_returns_auto_refund_at_approved_idx ON order_returns (auto_refund_at) WHERE status = 2 AND auto_refund_at IS NOT NULL;
CREATE INDEX order_returns_settled_outside_idx ON order_returns (seller_id, status_changed_at) WHERE status = 5;
CREATE INDEX order_returns_unvalued_approved_idx ON order_returns (status_changed_at) WHERE status = 2 AND valued_at IS NULL;
CREATE INDEX order_returns_xu_return_owed_idx ON order_returns (id) WHERE xu_return_owed;

CREATE TABLE order_direct_refunds (
    refund_key  TEXT PRIMARY KEY,
    order_id    TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    amount      BIGINT NOT NULL,
    refunded_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_direct_refunds_amount_check CHECK (amount > 0)
);

CREATE INDEX order_direct_refunds_order_idx ON order_direct_refunds (order_id);

CREATE TABLE seller_cod_flags (
    id              TEXT PRIMARY KEY,
    seller_id       TEXT NOT NULL,
    settled_count   INT NOT NULL,
    delivered_count INT NOT NULL,
    window_start    TIMESTAMPTZ NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at     TIMESTAMPTZ,
    resolved_by     TEXT NOT NULL DEFAULT '',
    outcome         TEXT,
    note            TEXT NOT NULL DEFAULT '',
    CONSTRAINT seller_cod_flags_state_check CHECK (
        (status = 'open' AND resolved_at IS NULL AND outcome IS NULL)
        OR (status = 'resolved' AND resolved_at IS NOT NULL AND outcome IS NOT NULL AND outcome IN ('dismissed', 'actioned')))
);

CREATE UNIQUE INDEX seller_cod_flags_one_open_idx ON seller_cod_flags (seller_id) WHERE status = 'open';
CREATE INDEX seller_cod_flags_seller_resolved_idx ON seller_cod_flags (seller_id, resolved_at);
CREATE INDEX seller_cod_flags_queue_idx ON seller_cod_flags (status, created_at, id);

CREATE TABLE seller_enforcement (
    seller_id  TEXT PRIMARY KEY,
    banned     BOOLEAN NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE shipments (
    id            TEXT PRIMARY KEY,
    order_id      TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    carrier       TEXT NOT NULL,
    tracking_code TEXT UNIQUE,
    status        INT NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX shipments_order_idx ON shipments (order_id);
CREATE INDEX shipments_tracking_code_idx ON shipments (tracking_code);

CREATE TABLE shipment_checkpoints (
    id          TEXT PRIMARY KEY,
    shipment_id TEXT NOT NULL REFERENCES shipments (id) ON DELETE CASCADE,
    timestamp   TIMESTAMPTZ NOT NULL DEFAULT now(),
    location    TEXT NOT NULL,
    description TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX shipment_checkpoints_shipment_idx ON shipment_checkpoints (shipment_id);

CREATE TABLE order_sagas (
    id              TEXT PRIMARY KEY,
    buyer_id        TEXT NOT NULL,
    status          INT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    idempotency_key TEXT,
    voucher_holds   TEXT[] NOT NULL DEFAULT '{}',
    flash_holds     TEXT[] NOT NULL DEFAULT '{}',
    xu_held         BOOLEAN NOT NULL DEFAULT false
);

CREATE INDEX order_sagas_buyer_idx ON order_sagas (buyer_id);
CREATE UNIQUE INDEX order_sagas_buyer_idem_key_uidx ON order_sagas (buyer_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE order_reservations (
    id         TEXT PRIMARY KEY,
    saga_id    TEXT NOT NULL,
    order_id   TEXT,
    seller_id  TEXT NOT NULL DEFAULT '',
    buyer_id   TEXT NOT NULL DEFAULT '',
    listing_id TEXT NOT NULL,
    variant_id TEXT NOT NULL DEFAULT '',
    quantity   INT NOT NULL,
    status     INT NOT NULL DEFAULT 1,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX order_reservations_saga_idx ON order_reservations (saga_id);
CREATE INDEX order_reservations_order_idx ON order_reservations (order_id);
CREATE INDEX order_reservations_sweep_idx ON order_reservations (status, expires_at);

CREATE TABLE listing_sales (
    listing_id TEXT PRIMARY KEY,
    sold_count BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT listing_sales_sold_count_nonneg CHECK (sold_count >= 0)
);

CREATE TABLE listing_sales_orders (
    order_id   TEXT NOT NULL,
    listing_id TEXT NOT NULL,
    quantity   INT NOT NULL,
    state      TEXT NOT NULL,
    PRIMARY KEY (order_id, listing_id),
    CONSTRAINT listing_sales_orders_state_check CHECK (state IN ('counted', 'reversed'))
);

CREATE INDEX listing_sales_orders_listing_idx ON listing_sales_orders (listing_id);

CREATE TABLE reconciliation_items (
    rule        TEXT NOT NULL,
    subject_id  TEXT NOT NULL,
    ours        TEXT NOT NULL,
    theirs      TEXT NOT NULL,
    first_seen  TIMESTAMPTZ NOT NULL,
    last_seen   TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    PRIMARY KEY (rule, subject_id)
);

CREATE INDEX reconciliation_items_unresolved_idx ON reconciliation_items (rule) WHERE resolved_at IS NULL;

CREATE TABLE reconciliation_runs (
    id           BIGSERIAL PRIMARY KEY,
    period_from  TIMESTAMPTZ NOT NULL,
    period_to    TIMESTAMPTZ NOT NULL,
    nightly      BOOLEAN NOT NULL,
    succeeded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX reconciliation_runs_nightly_idx ON reconciliation_runs (succeeded_at) WHERE nightly;

CREATE TABLE processed_events (
    event_id     TEXT NOT NULL,
    consumer     TEXT NOT NULL DEFAULT '',
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer, event_id)
);

CREATE TABLE order_outbox_events (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload        BYTEA NOT NULL,
    request_id     TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending',
    attempts       INT NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    topic          TEXT,
    traceparent    TEXT,
    seq            BIGSERIAL
);

CREATE INDEX idx_order_outbox_aggregate ON order_outbox_events (aggregate_id, created_at);
CREATE INDEX order_outbox_events_status_idx ON order_outbox_events (status);
CREATE INDEX order_outbox_events_agg_idx ON order_outbox_events (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX order_outbox_events_pending_idx ON order_outbox_events (seq) WHERE status = 'pending';
