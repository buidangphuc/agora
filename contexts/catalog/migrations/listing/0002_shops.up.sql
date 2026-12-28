CREATE TABLE shops_copy (
    shop_id      TEXT    PRIMARY KEY,
    owner_id     TEXT    NOT NULL UNIQUE,
    status       TEXT    NOT NULL,
    province     TEXT    NOT NULL,
    version      BIGINT  NOT NULL,
    featured_set BOOLEAN NOT NULL DEFAULT false
);

ALTER TABLE listings ADD COLUMN shop_id TEXT;
ALTER TABLE bundles ADD COLUMN shop_id TEXT;

CREATE TABLE featured_listings (
    shop_id    TEXT    NOT NULL,
    listing_id TEXT    NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    PRIMARY KEY (shop_id, listing_id)
);
CREATE INDEX featured_listings_listing_idx ON featured_listings (listing_id);

ALTER TABLE seller_status_applied ADD COLUMN account_held BOOLEAN NOT NULL DEFAULT false;
UPDATE seller_status_applied SET account_held = true
WHERE user_id IN (SELECT seller_id FROM listings WHERE status = 'held' AND moderation_reason_code = 'seller_enforcement');
