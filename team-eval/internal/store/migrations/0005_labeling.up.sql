ALTER TABLE eval_labels ADD COLUMN mode TEXT NOT NULL DEFAULT 'blind';
ALTER TABLE eval_labels ALTER COLUMN source SET DEFAULT 'batch';
ALTER TABLE eval_tasks DROP CONSTRAINT eval_tasks_batch_id_fkey, DROP CONSTRAINT eval_tasks_item_id_fkey;
