DROP INDEX IF EXISTS eval_review_items_trace_ts_idx;
ALTER TABLE eval_review_items DROP COLUMN IF EXISTS trace_ts;
