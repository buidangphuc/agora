ALTER TABLE eval_labels ALTER COLUMN task_id DROP NOT NULL;
ALTER TABLE eval_labels ALTER COLUMN item_id DROP NOT NULL;
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch', 'moderator_review'));
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_mode_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_mode_check CHECK (mode IN ('blind', 'assisted', 'covert'));
CREATE UNIQUE INDEX eval_review_items_trace_uidx ON eval_review_items (trace_id);
CREATE INDEX eval_review_items_open_idx ON eval_review_items (created_at, item_id) WHERE status = 'open';
