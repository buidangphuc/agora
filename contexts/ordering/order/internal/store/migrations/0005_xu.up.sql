ALTER TABLE orders
    ADD COLUMN xu_amount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN xu_release_owed BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT orders_xu_amount_check CHECK (xu_amount >= 0);
CREATE INDEX orders_xu_release_owed_idx ON orders (updated_at, id) WHERE xu_release_owed;
ALTER TABLE order_sagas ADD COLUMN xu_held BOOLEAN NOT NULL DEFAULT false;
