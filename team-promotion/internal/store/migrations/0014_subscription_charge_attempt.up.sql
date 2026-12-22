ALTER TABLE seller_subscriptions
    ADD COLUMN IF NOT EXISTS attempt_plan_id TEXT,
    ADD COLUMN IF NOT EXISTS attempt_period_seq BIGINT,
    ADD COLUMN IF NOT EXISTS attempt_amount BIGINT;
