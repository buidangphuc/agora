ALTER TABLE orders ADD COLUMN delivered_at TIMESTAMPTZ;
UPDATE orders SET delivered_at = COALESCE(shipped_at, completed_at, updated_at) WHERE status IN (3, 4);
UPDATE orders SET tracking_number = '' WHERE tracking_number <> '';
CREATE UNIQUE INDEX orders_tracking_number_key ON orders (tracking_number) WHERE tracking_number <> '';
ALTER TABLE order_undos DROP CONSTRAINT order_undos_actor_check,
    ADD CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement', 'delivery'));
