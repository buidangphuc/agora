CREATE INDEX CONCURRENTLY IF NOT EXISTS orders_flash_release_owed_idx ON orders (updated_at, id) WHERE flash_release_owed;
