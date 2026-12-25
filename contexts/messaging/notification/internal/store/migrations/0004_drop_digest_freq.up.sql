DROP INDEX IF EXISTS idx_notification_prefs_digest_freq;
ALTER TABLE notification_prefs DROP COLUMN digest_freq;
