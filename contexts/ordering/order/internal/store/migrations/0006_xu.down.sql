ALTER TABLE order_sagas DROP COLUMN xu_held;
DROP INDEX orders_xu_release_owed_idx;
ALTER TABLE orders
    DROP CONSTRAINT orders_xu_amount_check,
    DROP COLUMN xu_release_owed,
    DROP COLUMN xu_amount;
