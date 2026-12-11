ALTER TABLE eval_labels ADD COLUMN mode TEXT NOT NULL DEFAULT 'blind' CHECK (mode IN ('blind', 'assisted'));
ALTER TABLE eval_labels ALTER COLUMN source SET DEFAULT 'batch';
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch'));
ALTER TABLE eval_tasks DROP CONSTRAINT eval_tasks_item_id_fkey;
