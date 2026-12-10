DROP INDEX IF EXISTS eval_judge_scores_trace_judge_idx;
UPDATE eval_trace_snapshots SET arm = '' WHERE arm IS NULL;
UPDATE eval_trace_snapshots SET latency_ms = 0 WHERE latency_ms IS NULL;
UPDATE eval_trace_snapshots SET token_cost = 0 WHERE token_cost IS NULL;
ALTER TABLE eval_trace_snapshots
    ADD COLUMN question TEXT,
    ADD COLUMN answer TEXT,
    ADD COLUMN cards JSONB,
    ADD COLUMN context TEXT,
    ALTER COLUMN arm SET DEFAULT '',
    ALTER COLUMN arm SET NOT NULL,
    ALTER COLUMN latency_ms SET DEFAULT 0,
    ALTER COLUMN latency_ms SET NOT NULL,
    ALTER COLUMN token_cost SET DEFAULT 0,
    ALTER COLUMN token_cost SET NOT NULL;
