ALTER TABLE referral_rewards
    ADD COLUMN seller_id   VARCHAR(64),
    ADD COLUMN order_total BIGINT,
    ADD COLUMN signals     TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN resolution  TEXT   NOT NULL DEFAULT '',
    ADD COLUMN resolved_by TEXT   NOT NULL DEFAULT '',
    ADD COLUMN resolved_at TIMESTAMPTZ,
    ADD COLUMN note        TEXT   NOT NULL DEFAULT '';
ALTER TABLE referral_rewards DROP CONSTRAINT referral_rewards_status_check;
ALTER TABLE referral_rewards
    ADD CONSTRAINT referral_rewards_status_check CHECK (status IN ('PENDING', 'HELD', 'RELEASED', 'VOID')),
    ADD CONSTRAINT referral_rewards_signals_check
        CHECK (signals <@ ARRAY['self_shop', 'same_shop', 'signup_burst', 'small_order'] AND (status <> 'HELD' OR cardinality(signals) > 0)),
    ADD CONSTRAINT referral_rewards_resolution_check
        CHECK (resolution IN ('', 'RELEASE', 'VOID') AND (resolution = '') = (resolved_at IS NULL));
CREATE INDEX idx_referral_rewards_reviewed ON referral_rewards (status, created_at DESC, id DESC) WHERE cardinality(signals) > 0;
CREATE INDEX idx_referral_rewards_seller ON referral_rewards (seller_id);
CREATE INDEX idx_referral_rewards_resolver ON referral_rewards (resolved_by) WHERE resolved_by <> '';
