ALTER TABLE eval_review_items ADD COLUMN trace_ts TIMESTAMPTZ;
UPDATE eval_review_items r SET trace_ts = s.trace_ts FROM eval_trace_snapshots s WHERE s.trace_id = r.trace_id;
UPDATE eval_review_items SET trace_ts = created_at WHERE trace_ts IS NULL;
ALTER TABLE eval_review_items ALTER COLUMN trace_ts SET DEFAULT NOW();
ALTER TABLE eval_review_items ALTER COLUMN trace_ts SET NOT NULL;
CREATE INDEX eval_review_items_trace_ts_idx ON eval_review_items (trace_ts);
