CREATE TABLE referral_erased_users (
    user_hmac TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL
);
