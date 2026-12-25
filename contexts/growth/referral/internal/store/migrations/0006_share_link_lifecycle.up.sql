ALTER TABLE share_links
    ADD COLUMN dedupe_key   TEXT,
    ADD COLUMN last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
UPDATE share_links SET last_used_at = created_at;
ALTER TABLE share_links ADD CONSTRAINT share_links_dedupe_key_key UNIQUE (dedupe_key);
CREATE INDEX idx_share_links_creator ON share_links (created_by, created_at DESC) WHERE created_by <> '';
CREATE INDEX idx_share_links_unowned ON share_links (last_used_at) WHERE created_by = '' AND target_type <> 'referral';
