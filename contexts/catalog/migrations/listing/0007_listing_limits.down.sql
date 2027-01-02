ALTER TABLE shops_copy DROP CONSTRAINT shops_copy_status_check;
ALTER TABLE bundles DROP CONSTRAINT bundles_title_check;
DROP INDEX listing_variants_seller_sku_key;
ALTER TABLE listing_variants
    DROP CONSTRAINT listing_variants_sku_check,
    DROP CONSTRAINT listing_variants_image_check,
    DROP COLUMN seller_id;
ALTER TABLE listings
    DROP CONSTRAINT listings_category_fk,
    DROP CONSTRAINT listings_title_check,
    DROP CONSTRAINT listings_description_check,
    DROP CONSTRAINT listings_currency_check,
    DROP CONSTRAINT listings_status_check,
    DROP CONSTRAINT listings_held_prior_status_check,
    DROP CONSTRAINT listings_moderation_reason_check,
    DROP COLUMN category_ref;
