UPDATE listings SET title = COALESCE(NULLIF(left(btrim(title, E' \t\r\n'), 200), ''), 'N/A')
WHERE title <> btrim(title, E' \t\r\n') OR char_length(title) NOT BETWEEN 1 AND 200;
UPDATE listings SET description = left(description, 5000) WHERE char_length(description) > 5000;
UPDATE listings SET currency = 'VND' WHERE currency <> 'VND';
UPDATE listings SET category_id = '' WHERE category_id <> '' AND category_id NOT IN (SELECT id FROM categories);
UPDATE listings SET status = 'draft'
WHERE status NOT IN ('draft', 'published', 'rejected', 'pending_review', 'banned', 'held');
UPDATE listings SET held_prior_status = NULL
WHERE held_prior_status NOT IN ('draft', 'published', 'rejected', 'pending_review', 'banned', 'held');
UPDATE listings SET moderation_reason_code = 'other'
WHERE moderation_reason_code NOT IN ('', 'prohibited_item', 'counterfeit', 'scam', 'misleading', 'inappropriate',
    'duplicate', 'seller_enforcement', 'other', 'shop_not_active');

ALTER TABLE listings
    ADD COLUMN category_ref TEXT GENERATED ALWAYS AS (NULLIF(category_id, '')) STORED,
    ADD CONSTRAINT listings_category_fk FOREIGN KEY (category_ref) REFERENCES categories (id),
    ADD CONSTRAINT listings_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    ADD CONSTRAINT listings_description_check CHECK (char_length(description) <= 5000),
    ADD CONSTRAINT listings_currency_check CHECK (currency = 'VND'),
    ADD CONSTRAINT listings_status_check
        CHECK (status IN ('draft', 'published', 'rejected', 'pending_review', 'banned', 'held')),
    ADD CONSTRAINT listings_held_prior_status_check
        CHECK (held_prior_status IN ('draft', 'published', 'rejected', 'pending_review', 'banned', 'held')),
    ADD CONSTRAINT listings_moderation_reason_check
        CHECK (moderation_reason_code IN ('', 'prohibited_item', 'counterfeit', 'scam', 'misleading', 'inappropriate',
            'duplicate', 'seller_enforcement', 'other', 'shop_not_active'));

ALTER TABLE listing_variants ADD COLUMN seller_id TEXT NOT NULL DEFAULT '';
UPDATE listing_variants v SET seller_id = l.seller_id FROM listings l WHERE l.id = v.listing_id;
UPDATE listing_variants SET sku = btrim(sku, E' \t\r\n') WHERE sku <> btrim(sku, E' \t\r\n');
UPDATE listing_variants SET sku = '' WHERE sku <> '' AND sku !~ '^[A-Za-z0-9._-]{1,64}$';
UPDATE listing_variants v SET sku = ''
WHERE v.sku <> '' AND EXISTS (
    SELECT 1 FROM listing_variants o WHERE o.seller_id = v.seller_id AND o.sku = v.sku AND o.id < v.id);
UPDATE listing_variants SET image_url = ''
WHERE image_url <> '' AND image_url !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp|gif)$';

ALTER TABLE listing_variants
    ADD CONSTRAINT listing_variants_sku_check CHECK (sku = '' OR sku ~ '^[A-Za-z0-9._-]{1,64}$'),
    ADD CONSTRAINT listing_variants_image_check
        CHECK (image_url = '' OR image_url ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp|gif)$');
CREATE UNIQUE INDEX listing_variants_seller_sku_key ON listing_variants (seller_id, sku) WHERE sku <> '';

UPDATE bundles SET title = COALESCE(NULLIF(left(btrim(title, E' \t\r\n'), 120), ''), 'Combo')
WHERE title <> btrim(title, E' \t\r\n') OR char_length(title) NOT BETWEEN 1 AND 120;
ALTER TABLE bundles ADD CONSTRAINT bundles_title_check CHECK (char_length(title) BETWEEN 1 AND 120);

UPDATE shops_copy SET status = 'closed' WHERE status NOT IN ('active', 'closed', 'suspended');
ALTER TABLE shops_copy ADD CONSTRAINT shops_copy_status_check CHECK (status IN ('active', 'closed', 'suspended'));
