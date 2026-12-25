CREATE TABLE erased_sellers (
    user_hash TEXT        PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
