ALTER TABLE seller_subscriptions
    DROP COLUMN IF EXISTS attempt_amount,
    DROP COLUMN IF EXISTS attempt_period_seq,
    DROP COLUMN IF EXISTS attempt_plan_id;
