DROP TABLE order_direct_refunds;
ALTER TABLE orders
    DROP CONSTRAINT orders_direct_refunded_amount_check,
    DROP COLUMN direct_refunded_amount;
