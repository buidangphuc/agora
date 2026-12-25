CREATE TABLE users (
    id                       TEXT PRIMARY KEY,
    password_hash            TEXT NOT NULL,
    roles                    TEXT[] NOT NULL DEFAULT '{}',
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    status                   TEXT NOT NULL DEFAULT 'active',
    status_reason            TEXT,
    status_until             TIMESTAMPTZ,
    status_changed_at        TIMESTAMPTZ,
    seller_terms_version     TEXT,
    seller_terms_accepted_at TIMESTAMPTZ,
    deletion_requested_at    TIMESTAMPTZ,
    erase_after              TIMESTAMPTZ,
    must_change_password     BOOLEAN NOT NULL DEFAULT false,
    email                    TEXT,
    email_verified_at        TIMESTAMPTZ,
    pending_email            TEXT,
    phone                    TEXT,
    display_name             TEXT,
    CONSTRAINT users_status_check CHECK (status IN ('active', 'restricted', 'suspended', 'banned', 'deleted')),
    CONSTRAINT users_email_verified_check CHECK ((email IS NULL) = (email_verified_at IS NULL))
);

CREATE UNIQUE INDEX users_phone_uidx ON users (phone);
CREATE UNIQUE INDEX users_email_uidx ON users (lower(email));
CREATE INDEX users_status_idx ON users (status);
CREATE INDEX users_suspended_until_idx ON users (status_until, id) WHERE status = 'suspended';
CREATE INDEX users_erase_after_idx ON users (erase_after) WHERE erase_after IS NOT NULL;

CREATE TABLE user_addresses (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recipient_name TEXT NOT NULL,
    phone          TEXT NOT NULL,
    street         TEXT NOT NULL,
    is_default     BOOLEAN NOT NULL DEFAULT false,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    province_code  INTEGER NOT NULL CHECK (province_code > 0),
    ward_code      TEXT NOT NULL CHECK (ward_code ~ '^[0-9]{5}$')
);

CREATE INDEX user_addresses_user_idx ON user_addresses (user_id);

CREATE TABLE password_reset_tokens (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used       BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    mail_id    TEXT UNIQUE
);

CREATE INDEX password_reset_tokens_user_idx ON password_reset_tokens (user_id);
CREATE INDEX password_reset_tokens_expires_at_idx ON password_reset_tokens (expires_at);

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

CREATE TABLE sessions (
    id                 TEXT PRIMARY KEY,
    user_id            TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device             TEXT NOT NULL DEFAULT '',
    ip                 TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen          TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked            BOOLEAN NOT NULL DEFAULT false,
    refresh_hash       TEXT,
    prev_refresh_hash  TEXT,
    refresh_expires_at TIMESTAMPTZ,
    rotated_at         TIMESTAMPTZ,
    revoked_at         TIMESTAMPTZ
);

CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE UNIQUE INDEX sessions_refresh_hash_uidx ON sessions (refresh_hash);
CREATE INDEX sessions_prev_refresh_hash_idx ON sessions (prev_refresh_hash);
CREATE INDEX sessions_revoked_at_idx ON sessions (revoked_at) WHERE revoked AND revoked_at IS NOT NULL;

CREATE TABLE session_used_refresh_tokens (
    token_hash TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    used_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX session_used_refresh_tokens_session_idx ON session_used_refresh_tokens (session_id);

CREATE TABLE login_history (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ip         TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    success    BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX login_history_user_idx ON login_history (user_id, created_at DESC);

CREATE TABLE login_throttle (
    identifier_hmac BYTEA PRIMARY KEY,
    failures        INT NOT NULL,
    last_failed_at  TIMESTAMPTZ NOT NULL,
    blocked_until   TIMESTAMPTZ
);

CREATE INDEX login_throttle_last_failed_at_idx ON login_throttle (last_failed_at);

CREATE TABLE handoff_codes (
    code_hash   BYTEA PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source_sid  TEXT NOT NULL,
    target_app  TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    redeemed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX handoff_codes_expires_at_idx ON handoff_codes (expires_at);
CREATE INDEX handoff_codes_user_id_idx ON handoff_codes (user_id, expires_at);

CREATE TABLE consents (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id),
    purpose     TEXT NOT NULL,
    granted     BOOLEAN NOT NULL,
    version     TEXT NOT NULL,
    source      TEXT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX consents_user_recorded_idx ON consents (user_id, recorded_at DESC, id DESC);

CREATE TABLE identity_outbox_events (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload        BYTEA NOT NULL,
    request_id     TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending',
    attempts       INT NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    topic          TEXT,
    traceparent    TEXT,
    seq            BIGSERIAL
);

CREATE INDEX identity_outbox_claim_idx ON identity_outbox_events (available_at, created_at) WHERE status = 'pending';
CREATE INDEX identity_outbox_status_idx ON identity_outbox_events (status);
CREATE INDEX identity_outbox_events_status_idx ON identity_outbox_events (status);
CREATE INDEX identity_outbox_events_agg_idx ON identity_outbox_events (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX identity_outbox_events_pending_idx ON identity_outbox_events (seq) WHERE status = 'pending';
