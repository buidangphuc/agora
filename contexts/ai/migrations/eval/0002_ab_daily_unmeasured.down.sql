UPDATE eval_ab_daily SET p95_latency_ms = 0 WHERE p95_latency_ms IS NULL;
UPDATE eval_ab_daily SET token_cost = 0 WHERE token_cost IS NULL;

ALTER TABLE eval_ab_daily
    ALTER COLUMN p95_latency_ms SET DEFAULT 0,
    ALTER COLUMN p95_latency_ms SET NOT NULL,
    ALTER COLUMN token_cost SET DEFAULT 0,
    ALTER COLUMN token_cost SET NOT NULL;
