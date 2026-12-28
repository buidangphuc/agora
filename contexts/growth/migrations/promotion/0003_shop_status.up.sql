CREATE TABLE promotion_shop_status (
    shop_id text PRIMARY KEY,
    owner_id text NOT NULL,
    status text NOT NULL,
    version bigint NOT NULL
);
CREATE INDEX promotion_shop_status_owner_idx ON promotion_shop_status (owner_id);
