DROP INDEX idx_referral_rewards_resolver;
DROP INDEX idx_referral_rewards_seller;
DROP INDEX idx_referral_rewards_reviewed;
ALTER TABLE referral_rewards DROP CONSTRAINT referral_rewards_resolution_check;
ALTER TABLE referral_rewards DROP CONSTRAINT referral_rewards_signals_check;
ALTER TABLE referral_rewards DROP CONSTRAINT referral_rewards_status_check;
UPDATE referral_rewards SET status = 'PENDING' WHERE status = 'HELD';
ALTER TABLE referral_rewards
    ADD CONSTRAINT referral_rewards_status_check CHECK (status IN ('PENDING', 'RELEASED', 'VOID')),
    DROP COLUMN note,
    DROP COLUMN resolved_at,
    DROP COLUMN resolved_by,
    DROP COLUMN resolution,
    DROP COLUMN signals,
    DROP COLUMN order_total,
    DROP COLUMN seller_id;
