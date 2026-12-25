ALTER TABLE eval_ab_daily
    ALTER COLUMN p95_latency_ms DROP NOT NULL,
    ALTER COLUMN p95_latency_ms DROP DEFAULT,
    ALTER COLUMN token_cost DROP NOT NULL,
    ALTER COLUMN token_cost DROP DEFAULT;

UPDATE eval_ab_daily SET p95_latency_ms = NULL WHERE p95_latency_ms = 0;
UPDATE eval_ab_daily SET token_cost = NULL WHERE token_cost = 0;
