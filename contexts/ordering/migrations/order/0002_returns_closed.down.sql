DROP INDEX orders_returns_unclosed_idx;

ALTER TABLE orders DROP COLUMN returns_closed_at;
