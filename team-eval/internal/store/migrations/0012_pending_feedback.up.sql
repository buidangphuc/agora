CREATE TABLE eval_pending_feedback (
    request_id     TEXT NOT NULL,
    principal_id   TEXT NOT NULL,
    principal_hmac TEXT NOT NULL,
    verdict        TEXT NOT NULL CHECK (verdict IN ('pass', 'fail')),
    expires_at     TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (request_id, principal_id)
);
CREATE INDEX eval_pending_feedback_expires_idx ON eval_pending_feedback (expires_at);
CREATE INDEX eval_pending_feedback_principal_idx ON eval_pending_feedback (principal_id);

REVOKE ALL ON eval_pending_feedback FROM eval_ro;
GRANT SELECT, INSERT, UPDATE, DELETE ON eval_pending_feedback TO eval_svc;
