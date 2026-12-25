CREATE TABLE mock_mails (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    to_address TEXT NOT NULL,
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mock_mails_user_id ON mock_mails (user_id);
CREATE INDEX idx_mock_mails_created_at ON mock_mails (created_at);
