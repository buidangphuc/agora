CREATE INDEX orders_created_idx ON orders (created_at DESC, id DESC);
CREATE INDEX orders_status_created_idx ON orders (status, created_at DESC, id DESC);
CREATE INDEX order_returns_created_idx ON order_returns (created_at, id);
CREATE INDEX order_returns_status_created_idx ON order_returns (status, created_at, id);
