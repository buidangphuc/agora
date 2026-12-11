ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch', 'moderator_review', 'buyer_thumb'));
CREATE UNIQUE INDEX eval_labels_buyer_thumb_uidx ON eval_labels (trace_id, labeler_id) WHERE source = 'buyer_thumb';
