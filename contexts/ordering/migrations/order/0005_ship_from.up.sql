ALTER TABLE orders ADD COLUMN ship_from_province integer NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN estimated_delivery_at timestamptz NULL;
