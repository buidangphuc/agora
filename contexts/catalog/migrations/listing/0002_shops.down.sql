ALTER TABLE seller_status_applied DROP COLUMN account_held;
DROP TABLE IF EXISTS featured_listings;
ALTER TABLE bundles DROP COLUMN shop_id;
ALTER TABLE listings DROP COLUMN shop_id;
DROP TABLE IF EXISTS shops_copy;
