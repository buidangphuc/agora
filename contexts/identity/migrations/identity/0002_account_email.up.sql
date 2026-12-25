ALTER TABLE users
    ADD COLUMN email             TEXT,
    ADD COLUMN email_verified_at TIMESTAMPTZ,
    ADD COLUMN pending_email     TEXT,
    ADD CONSTRAINT users_email_verified_check CHECK ((email IS NULL) = (email_verified_at IS NULL));

CREATE TABLE account_mails (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    TEXT NOT NULL,
    token_hash TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);

CREATE INDEX account_mails_user_idx ON account_mails (user_id, purpose, created_at DESC);
CREATE INDEX account_mails_expires_at_idx ON account_mails (expires_at);
CREATE INDEX password_reset_tokens_expires_at_idx ON password_reset_tokens (expires_at);
