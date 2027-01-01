UPDATE order_undos SET actor = 'system' WHERE actor = 'delivery';
UPDATE order_reservations SET status = 4 WHERE status = 7;
UPDATE orders SET cancel_reason = 5 WHERE cancel_reason IN (9, 10, 11, 12);
UPDATE order_returns SET status = 3 WHERE status = 7;
ALTER TABLE order_undos DROP CONSTRAINT order_undos_actor_check,
    ADD CONSTRAINT order_undos_actor_check CHECK (actor IN ('buyer', 'seller', 'staff', 'system', 'dispute', 'enforcement'));
DROP INDEX orders_tracking_number_key;
ALTER TABLE orders DROP COLUMN delivered_at;
