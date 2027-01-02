UPDATE reviews SET media_urls = ARRAY(
    SELECT u FROM unnest(media_urls) WITH ORDINALITY AS t (u, i)
    WHERE u ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[.](jpg|png|webp|gif)$' ORDER BY i LIMIT 5)
    WHERE media_urls <> '{}';
UPDATE disputes SET evidence_urls = ARRAY(
    SELECT u FROM unnest(evidence_urls) WITH ORDINALITY AS t (u, i)
    WHERE u ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[.](jpg|png|webp|gif)$' ORDER BY i LIMIT 5)
    WHERE evidence_urls <> '{}';
UPDATE reviews SET comment = left(comment, 2000), hide_reason = left(hide_reason, 500)
    WHERE char_length(comment) > 2000 OR char_length(hide_reason) > 500;
UPDATE disputes SET reason = left(reason, 1000), resolution = left(resolution, 1000)
    WHERE char_length(reason) > 1000 OR char_length(resolution) > 1000;
UPDATE product_questions SET question_text = left(question_text, 1000) WHERE char_length(question_text) > 1000;
UPDATE product_answers SET answer_text = left(answer_text, 1000) WHERE char_length(answer_text) > 1000;
UPDATE collections SET name = left(name, 80) WHERE char_length(name) > 80;
DELETE FROM reports WHERE target_type <> 'LISTING' OR status NOT IN ('OPEN', 'ACTIONED', 'DISMISSED');
UPDATE reports SET note = left(note, 500), resolution_note = left(resolution_note, 500)
    WHERE char_length(note) > 500 OR char_length(resolution_note) > 500;

ALTER TABLE reviews ADD COLUMN hide_reason_code VARCHAR(32) NOT NULL DEFAULT '';
UPDATE reviews SET hide_reason_code = 'OTHER' WHERE hidden_at IS NOT NULL;
ALTER TABLE reviews
    ADD CONSTRAINT reviews_hide_reason_code_check CHECK (
        hide_reason_code IN ('', 'SPAM', 'OFFENSIVE', 'PERSONAL_DATA', 'OFF_TOPIC', 'FAKE', 'OTHER')),
    ADD CONSTRAINT reviews_comment_length_check CHECK (char_length(comment) <= 2000),
    ADD CONSTRAINT reviews_hide_reason_length_check CHECK (char_length(hide_reason) <= 500),
    ADD CONSTRAINT reviews_media_urls_check CHECK (
        array_position(media_urls, NULL) IS NULL AND array_to_string(media_urls, ',') ~ '^(([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[.](jpg|png|webp|gif))(,|$)){0,5}$');

ALTER TABLE disputes ADD COLUMN reason_code VARCHAR(32) NOT NULL DEFAULT 'OTHER';
ALTER TABLE disputes ALTER COLUMN reason_code DROP DEFAULT;
ALTER TABLE disputes
    ADD CONSTRAINT disputes_reason_code_check CHECK (
        reason_code IN ('NOT_RECEIVED', 'NOT_AS_DESCRIBED', 'DAMAGED', 'WRONG_ITEM', 'MISSING_ITEMS',
                        'COUNTERFEIT', 'REFUND_REFUSED', 'OTHER')),
    ADD CONSTRAINT disputes_reason_length_check CHECK (char_length(reason) <= 1000),
    ADD CONSTRAINT disputes_resolution_length_check CHECK (char_length(resolution) <= 1000),
    ADD CONSTRAINT disputes_evidence_urls_check CHECK (
        array_position(evidence_urls, NULL) IS NULL AND array_to_string(evidence_urls, ',') ~ '^(([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[.](jpg|png|webp|gif))(,|$)){0,5}$');

ALTER TABLE product_questions
    ADD CONSTRAINT product_questions_text_length_check CHECK (char_length(question_text) <= 1000);
ALTER TABLE product_answers
    ADD CONSTRAINT product_answers_text_length_check CHECK (char_length(answer_text) <= 1000);
ALTER TABLE collections
    ADD CONSTRAINT collections_name_length_check CHECK (char_length(name) <= 80);
ALTER TABLE reports
    ADD CONSTRAINT reports_target_type_check CHECK (target_type IN ('LISTING')),
    ADD CONSTRAINT reports_status_check CHECK (status IN ('OPEN', 'ACTIONED', 'DISMISSED')),
    ADD CONSTRAINT reports_note_length_check CHECK (char_length(note) <= 500),
    ADD CONSTRAINT reports_resolution_note_length_check CHECK (char_length(resolution_note) <= 500);
