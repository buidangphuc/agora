ALTER TABLE flash_sale_campaigns
    ADD COLUMN per_buyer_limit BIGINT NOT NULL DEFAULT 0
    CONSTRAINT flash_sale_campaigns_per_buyer_limit_check CHECK (per_buyer_limit >= 0);

ALTER TABLE flash_sale_holds ADD COLUMN buyer_id TEXT NOT NULL DEFAULT '';

CREATE INDEX flash_sale_holds_buyer_idx ON flash_sale_holds (campaign_id, buyer_id) WHERE buyer_id <> '';
