DROP INDEX idx_share_links_unowned;
DROP INDEX idx_share_links_creator;
ALTER TABLE share_links
    DROP COLUMN last_used_at,
    DROP COLUMN dedupe_key;
