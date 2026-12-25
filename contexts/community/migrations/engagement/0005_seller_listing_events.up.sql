CREATE TABLE seller_listing_events (
    listing_id    TEXT        PRIMARY KEY,
    last_event_at TIMESTAMPTZ NOT NULL
);
