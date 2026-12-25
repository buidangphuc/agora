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
