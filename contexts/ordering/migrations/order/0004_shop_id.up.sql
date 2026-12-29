ALTER TABLE cart_items ADD COLUMN shop_id text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN shop_id text NOT NULL DEFAULT '';
