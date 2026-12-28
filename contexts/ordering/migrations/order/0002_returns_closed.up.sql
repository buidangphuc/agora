ALTER TABLE orders ADD COLUMN returns_closed_at TIMESTAMPTZ;

CREATE INDEX orders_returns_unclosed_idx ON orders (return_window_ends_at, id) WHERE status = 4 AND returns_closed_at IS NULL;
