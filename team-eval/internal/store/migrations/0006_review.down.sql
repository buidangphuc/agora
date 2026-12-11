DROP INDEX IF EXISTS eval_review_items_open_idx;
DROP INDEX IF EXISTS eval_review_items_trace_uidx;
DELETE FROM eval_labels WHERE source = 'moderator_review';
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_mode_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_mode_check CHECK (mode IN ('blind', 'assisted'));
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch'));
ALTER TABLE eval_labels ALTER COLUMN item_id SET NOT NULL;
ALTER TABLE eval_labels ALTER COLUMN task_id SET NOT NULL;
