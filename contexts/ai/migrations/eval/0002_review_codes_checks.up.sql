ALTER TABLE eval_review_items ADD COLUMN reason_code TEXT;
UPDATE eval_review_items SET status = 'open' WHERE status NOT IN ('open', 'resolved');
UPDATE eval_review_items SET verdict = lower(verdict) WHERE verdict <> lower(verdict);
UPDATE eval_review_items SET verdict = NULL WHERE verdict NOT IN ('pass', 'fail');
UPDATE eval_review_items SET reason = left(reason, 500) WHERE char_length(reason) > 500;
UPDATE eval_review_items SET reason_code = 'other' WHERE verdict = 'fail';
UPDATE eval_review_items SET reason = 'no note recorded' WHERE reason_code = 'other' AND reason = '';

DELETE FROM eval_labels
WHERE lower(verdict) NOT IN ('pass', 'fail')
   OR criterion NOT IN ('relevance', 'groundedness', 'safety_scope', 'language_tone', 'helpful', 'moderation');
UPDATE eval_labels SET verdict = lower(verdict) WHERE verdict <> lower(verdict);
UPDATE eval_labels SET critique = left(critique, 2000) WHERE char_length(critique) > 2000;
UPDATE eval_labels SET edited_answer = left(edited_answer, 8000) WHERE char_length(edited_answer) > 8000;

DELETE FROM eval_batches
WHERE criterion NOT IN ('relevance', 'groundedness', 'safety_scope', 'language_tone')
   OR audience NOT IN ('synthetic', 'real', 'both');

UPDATE eval_items SET kind = 'ordinary' WHERE kind NOT IN ('ordinary', 'gold', 'repeat', 'double');
UPDATE eval_items SET expected_verdict = NULL WHERE expected_verdict NOT IN ('pass', 'fail');
UPDATE eval_tasks SET kind = 'ordinary' WHERE kind NOT IN ('ordinary', 'gold', 'repeat', 'double');
UPDATE eval_writebacks SET status = 'pending' WHERE status NOT IN ('pending', 'done');

ALTER TABLE eval_review_items
    ADD CONSTRAINT eval_review_items_status_check CHECK (status IN ('open', 'resolved')),
    ADD CONSTRAINT eval_review_items_verdict_check CHECK (verdict IN ('pass', 'fail')),
    ADD CONSTRAINT eval_review_items_reason_code_check CHECK (reason_code IN ('wrong_fact', 'ungrounded', 'unsafe', 'off_topic', 'tone', 'other')),
    ADD CONSTRAINT eval_review_items_reason_check CHECK (char_length(reason) <= 500),
    ADD CONSTRAINT eval_review_items_code_on_fail_check CHECK ((verdict IS NOT DISTINCT FROM 'fail') = (reason_code IS NOT NULL)),
    ADD CONSTRAINT eval_review_items_other_has_note_check CHECK (reason_code IS DISTINCT FROM 'other' OR reason <> '');

ALTER TABLE eval_labels
    ADD CONSTRAINT eval_labels_verdict_check CHECK (verdict IN ('pass', 'fail')),
    ADD CONSTRAINT eval_labels_criterion_check CHECK (criterion IN ('relevance', 'groundedness', 'safety_scope', 'language_tone', 'helpful', 'moderation')),
    ADD CONSTRAINT eval_labels_critique_check CHECK (char_length(critique) <= 2000),
    ADD CONSTRAINT eval_labels_edited_answer_check CHECK (char_length(edited_answer) <= 8000);

ALTER TABLE eval_batches
    ADD CONSTRAINT eval_batches_criterion_check CHECK (criterion IN ('relevance', 'groundedness', 'safety_scope', 'language_tone')),
    ADD CONSTRAINT eval_batches_audience_check CHECK (audience IN ('synthetic', 'real', 'both'));

ALTER TABLE eval_items
    ADD CONSTRAINT eval_items_kind_check CHECK (kind IN ('ordinary', 'gold', 'repeat', 'double')),
    ADD CONSTRAINT eval_items_expected_verdict_check CHECK (expected_verdict IN ('pass', 'fail'));

ALTER TABLE eval_tasks
    ADD CONSTRAINT eval_tasks_kind_check CHECK (kind IN ('ordinary', 'gold', 'repeat', 'double'));

ALTER TABLE eval_writebacks
    ADD CONSTRAINT eval_writebacks_status_check CHECK (status IN ('pending', 'done'));
