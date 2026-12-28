CREATE TABLE payment_account_status (
    user_id text PRIMARY KEY,
    status text NOT NULL,
    changed_at timestamptz NOT NULL
);
