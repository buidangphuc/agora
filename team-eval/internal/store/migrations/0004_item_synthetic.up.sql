ALTER TABLE eval_items ADD COLUMN synthetic BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX eval_items_batch_synthetic_idx ON eval_items (batch_id, synthetic);
