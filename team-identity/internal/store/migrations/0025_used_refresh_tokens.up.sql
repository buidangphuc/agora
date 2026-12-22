CREATE TABLE IF NOT EXISTS session_used_refresh_tokens (
    token_hash TEXT        PRIMARY KEY,
    session_id TEXT        NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    used_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS session_used_refresh_tokens_session_idx ON session_used_refresh_tokens (session_id);
