DROP INDEX flash_sale_holds_buyer_idx;

ALTER TABLE flash_sale_holds DROP COLUMN buyer_id;

ALTER TABLE flash_sale_campaigns DROP COLUMN per_buyer_limit;
