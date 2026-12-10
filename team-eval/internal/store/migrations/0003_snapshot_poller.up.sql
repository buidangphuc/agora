ALTER TABLE eval_trace_snapshots
    DROP COLUMN question,
    DROP COLUMN answer,
    DROP COLUMN cards,
    DROP COLUMN context,
    ALTER COLUMN arm DROP NOT NULL,
    ALTER COLUMN arm DROP DEFAULT,
    ALTER COLUMN latency_ms DROP NOT NULL,
    ALTER COLUMN latency_ms DROP DEFAULT,
    ALTER COLUMN token_cost DROP NOT NULL,
    ALTER COLUMN token_cost DROP DEFAULT;
UPDATE eval_trace_snapshots SET arm = NULL WHERE arm = '';
CREATE UNIQUE INDEX eval_judge_scores_trace_judge_idx ON eval_judge_scores (trace_id, judge);
