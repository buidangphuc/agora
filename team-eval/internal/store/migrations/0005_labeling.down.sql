ALTER TABLE eval_tasks ADD CONSTRAINT eval_tasks_item_id_fkey FOREIGN KEY (item_id) REFERENCES eval_items (item_id) ON DELETE CASCADE;
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ALTER COLUMN source SET DEFAULT 'labeler';
ALTER TABLE eval_labels DROP COLUMN mode;
