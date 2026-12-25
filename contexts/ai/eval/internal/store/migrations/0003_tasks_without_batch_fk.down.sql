DELETE FROM eval_tasks t WHERE NOT EXISTS (SELECT 1 FROM eval_batches b WHERE b.batch_id = t.batch_id);

ALTER TABLE eval_tasks
    ADD CONSTRAINT eval_tasks_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES eval_batches (batch_id) ON DELETE CASCADE;
