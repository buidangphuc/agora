ALTER TABLE reports
    DROP CONSTRAINT reports_target_type_check,
    DROP CONSTRAINT reports_status_check,
    DROP CONSTRAINT reports_note_length_check,
    DROP CONSTRAINT reports_resolution_note_length_check;
ALTER TABLE collections DROP CONSTRAINT collections_name_length_check;
ALTER TABLE product_answers DROP CONSTRAINT product_answers_text_length_check;
ALTER TABLE product_questions DROP CONSTRAINT product_questions_text_length_check;
ALTER TABLE disputes
    DROP CONSTRAINT disputes_reason_length_check,
    DROP CONSTRAINT disputes_resolution_length_check,
    DROP CONSTRAINT disputes_evidence_urls_check,
    DROP COLUMN reason_code;
ALTER TABLE reviews
    DROP CONSTRAINT reviews_comment_length_check,
    DROP CONSTRAINT reviews_hide_reason_length_check,
    DROP CONSTRAINT reviews_media_urls_check,
    DROP COLUMN hide_reason_code;
