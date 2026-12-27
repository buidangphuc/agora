CREATE TABLE promotion_account_status (
    user_id text PRIMARY KEY,
    status text NOT NULL,
    until timestamptz,
    changed_at timestamptz NOT NULL
);
