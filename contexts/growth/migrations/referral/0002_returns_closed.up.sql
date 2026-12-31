ALTER TABLE referral_rewards ADD COLUMN returns_closed_at TIMESTAMPTZ;
DROP INDEX idx_referral_rewards_status_release;
CREATE INDEX idx_referral_rewards_status_closed ON referral_rewards (status, returns_closed_at, id);

CREATE TABLE referral_closed_orders (
    order_id         VARCHAR(64) PRIMARY KEY,
    closed_at        TIMESTAMPTZ NOT NULL,
    all_goods_undone BOOLEAN     NOT NULL
);
CREATE INDEX idx_referral_closed_orders_at ON referral_closed_orders (closed_at);
