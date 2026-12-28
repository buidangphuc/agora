CREATE TABLE released_orders (
    order_id    TEXT PRIMARY KEY,
    seller_id   TEXT NOT NULL,
    released_at TIMESTAMPTZ NOT NULL
);
