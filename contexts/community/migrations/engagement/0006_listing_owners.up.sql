CREATE TABLE listing_owners (
    listing_id TEXT PRIMARY KEY,
    seller_id  TEXT NOT NULL
);
CREATE INDEX listing_owners_seller_idx ON listing_owners (seller_id);
INSERT INTO listing_owners (listing_id, seller_id)
SELECT listing_id, seller_id FROM seller_listings
ON CONFLICT (listing_id) DO NOTHING;
