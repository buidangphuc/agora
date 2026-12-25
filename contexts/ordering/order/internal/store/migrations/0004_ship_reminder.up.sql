ALTER TABLE orders ADD COLUMN ship_reminder_sent_at TIMESTAMPTZ;

CREATE INDEX orders_ship_by_unreminded_idx ON orders (ship_by) WHERE status IN (1, 2) AND ship_by IS NOT NULL AND ship_reminder_sent_at IS NULL;
