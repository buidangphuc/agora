DROP INDEX IF EXISTS eval_labels_buyer_thumb_uidx;
DELETE FROM eval_labels WHERE source = 'buyer_thumb';
ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch', 'moderator_review'));
