DROP TABLE IF EXISTS referral_closed_orders;
DROP INDEX IF EXISTS idx_referral_rewards_status_closed;
ALTER TABLE referral_rewards DROP COLUMN returns_closed_at;
CREATE INDEX idx_referral_rewards_status_release ON referral_rewards (status, release_at);
