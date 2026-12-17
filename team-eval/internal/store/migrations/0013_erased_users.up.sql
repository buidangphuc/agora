CREATE TABLE eval_erased_users (
    user_hmac  TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

REVOKE ALL ON eval_erased_users FROM eval_ro;
GRANT SELECT, INSERT ON eval_erased_users TO eval_svc;

ALTER TABLE eval_review_items ADD COLUMN user_hmac TEXT NOT NULL DEFAULT '';
CREATE INDEX eval_review_items_user_idx ON eval_review_items (user_hmac) WHERE user_hmac <> '';
