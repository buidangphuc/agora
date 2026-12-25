CREATE TABLE listing_decision_seen (
    listing_id TEXT PRIMARY KEY,
    decided_at TIMESTAMPTZ NOT NULL
);
