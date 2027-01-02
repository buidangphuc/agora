CREATE TABLE picture_uploads (
    object_key VARCHAR(48) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    purpose VARCHAR(32) NOT NULL,
    content_type VARCHAR(32) NOT NULL,
    size_bytes BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT picture_uploads_purpose_check CHECK (purpose IN ('REVIEW', 'DISPUTE_EVIDENCE')),
    CONSTRAINT picture_uploads_content_type_check CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp')),
    CONSTRAINT picture_uploads_size_check CHECK (size_bytes BETWEEN 1 AND 5242880)
);

CREATE INDEX idx_picture_uploads_user ON picture_uploads (user_id, expires_at);
