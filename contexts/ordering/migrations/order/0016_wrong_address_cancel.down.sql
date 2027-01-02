UPDATE orders SET cancel_reason = 5 WHERE cancel_reason = 13;
ALTER TABLE orders
    DROP CONSTRAINT orders_cancel_reason_check,
    ADD CONSTRAINT orders_cancel_reason_check CHECK (cancel_reason IN (0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12));
