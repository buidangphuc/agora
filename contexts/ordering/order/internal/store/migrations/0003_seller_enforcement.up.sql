CREATE TABLE seller_enforcement (
    seller_id  TEXT PRIMARY KEY,
    banned     BOOLEAN NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL
);
