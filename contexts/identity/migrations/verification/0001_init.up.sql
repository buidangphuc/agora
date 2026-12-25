CREATE TABLE kyc_submissions (
    id            VARCHAR(64) PRIMARY KEY,
    user_id       VARCHAR(64) NOT NULL,
    doc_type      VARCHAR(64) NOT NULL,
    doc_ref       VARCHAR(512) NOT NULL,
    status        VARCHAR(16) NOT NULL DEFAULT 'PENDING'
                  CHECK (status IN ('PENDING', 'VERIFIED', 'REJECTED')),
    reviewed_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reason_code   VARCHAR(64),
    superseded_at TIMESTAMPTZ,
    CONSTRAINT kyc_submissions_doc_type_check
        CHECK (doc_type IN ('national_id', 'passport', 'business_license')),
    CONSTRAINT kyc_submissions_reason_code_check
        CHECK (reason_code IN ('document_unreadable', 'document_expired', 'document_mismatch', 'document_type_invalid', 'suspected_fraud', 'other'))
);
CREATE INDEX idx_kyc_submissions_user_id ON kyc_submissions (user_id, created_at DESC);

CREATE TABLE kyc_upload_grants (
    object_key   VARCHAR(512) PRIMARY KEY,
    user_id      VARCHAR(64) NOT NULL,
    content_type VARCHAR(64) NOT NULL,
    size_bytes   BIGINT NOT NULL,
    issued_at    TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ
);
CREATE INDEX idx_kyc_upload_grants_user_open ON kyc_upload_grants (user_id, expires_at) WHERE used_at IS NULL;

CREATE TABLE kyc_documents (
    submission_id VARCHAR(64) NOT NULL REFERENCES kyc_submissions (id) ON DELETE CASCADE,
    doc_index     INT NOT NULL,
    object_key    VARCHAR(512) NOT NULL UNIQUE,
    content_type  VARCHAR(64) NOT NULL,
    size_bytes    BIGINT NOT NULL,
    deleted_at    TIMESTAMPTZ,
    etag          TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (submission_id, doc_index)
);
