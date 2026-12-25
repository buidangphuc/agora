ALTER TABLE reports ADD CONSTRAINT reports_reason_code_check
    CHECK (reason_code IN ('prohibited_item', 'counterfeit', 'scam', 'misleading', 'inappropriate', 'other'));
