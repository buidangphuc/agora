ALTER TABLE notification_prefs ADD COLUMN digest_freq INT NOT NULL DEFAULT 0;
CREATE INDEX idx_notification_prefs_digest_freq ON notification_prefs (digest_freq);
