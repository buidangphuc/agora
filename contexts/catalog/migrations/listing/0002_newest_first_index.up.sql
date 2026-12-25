CREATE INDEX listings_status_newest_idx ON listings (status, created_at DESC, id DESC);
