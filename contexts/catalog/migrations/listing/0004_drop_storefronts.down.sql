CREATE TABLE storefronts (
    seller_id  TEXT        PRIMARY KEY,
    slug       TEXT        NOT NULL,
    config     JSONB       NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX storefronts_slug_key ON storefronts (slug);
