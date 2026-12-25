CREATE TABLE login_throttle (
    identifier_hmac BYTEA PRIMARY KEY,
    failures        INT NOT NULL,
    last_failed_at  TIMESTAMPTZ NOT NULL,
    blocked_until   TIMESTAMPTZ
);

CREATE INDEX login_throttle_last_failed_at_idx ON login_throttle (last_failed_at);
CREATE INDEX users_suspended_until_idx ON users (status_until, id) WHERE status = 'suspended';
