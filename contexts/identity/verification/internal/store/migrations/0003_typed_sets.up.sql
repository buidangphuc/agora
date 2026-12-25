ALTER TABLE kyc_submissions
    ADD CONSTRAINT kyc_submissions_doc_type_check
        CHECK (doc_type IN ('national_id', 'passport', 'business_license')),
    ADD CONSTRAINT kyc_submissions_reason_code_check
        CHECK (reason_code IN ('document_unreadable', 'document_expired', 'document_mismatch', 'document_type_invalid', 'suspected_fraud', 'other'));
